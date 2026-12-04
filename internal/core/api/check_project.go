package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ProjectAsk is what the layer above gives check in a project: the tables and
// the program's answers the read needs, the clock, and the names list's path.
// Nothing in it is read from the repository.
type ProjectAsk struct {
	Readers Readers
	Tiers   TierTable
	// Plugins is the ports the tools' installed plugins are read through; its
	// zero value reads no tool (ErrNoPlugin).
	Plugins AuditPlugins
	TOML    TOML
	// Today is the date, YYYY-MM-DD; nil gives no date.
	Today func() string
	// NamesFile is the private names list's path; "" when none is named.
	NamesFile string
	// OpenHistory opens the repository's history for the names, tracked-files
	// and counts checks, nil in a build with no git; BaseRef is the ref whose
	// merge base with HEAD the counts are taken against, "" for DefaultBase.
	OpenHistory func() (port.History, error)
	BaseRef     string
	// Files names the project's files beside the pin; a file with no name is
	// not read.
	Files ProjectNames
	// WithdrawnDays is how old the last fetch may be before the withdrawn
	// list is read as not checked.
	WithdrawnDays int
}

// CheckProjectAt finds the project the working folder start is in, with the
// pin at pinFile, and checks it (project.Load, then CheckProject). A project
// that is not there to load (no repository, a source not there), a pin that is
// refused and a pin newer than this gragas reads are each ErrNotReady, in the
// project's own words: the caller ends the run on not ready.
func CheckProjectAt(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.ProjectCheck, error) {
	l, err := project.Load(ctx, p.Tree, p.FileNames, p.Remote, start, pinFile)
	if err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if l.Records, err = project.ReadRecords(p.Tree, l, project.Names(ask.Files)); err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	return checkProject(ctx, p, l, ask)
}

// bookReady is ErrNotReady when the rulebook the pin names cannot judge the
// project: it has findings or no rule, lacks a part or a kind the pin names,
// or a rule of the pinned parts gives a path that is not a glob it reads
// (globsUnread).
func bookReady(rep BookReport, l project.Loaded) error {
	if len(rep.Findings) > 0 {
		return fmt.Errorf("%w: the rulebook the pin names has %d finding(s), the first: %s: %s; run gragas check in it", ErrNotReady, len(rep.Findings), rep.Findings[0].Entity, rep.Findings[0].Msg)
	}
	if len(rep.Book.Rules) == 0 {
		return fmt.Errorf("%w: the rulebook the pin names holds no rule", ErrNotReady)
	}
	if lacking := partsLacking(rep.Book, l.Pin.Parts); len(lacking) > 0 {
		return fmt.Errorf("%w: %s names %s, which the rulebook does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if lacking := kindsLacking(rep.Book, l.Pin.Kinds); len(lacking) > 0 {
		return fmt.Errorf("%w: %s declares the kind %s, which the rulebook's structure does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if rule, why := globsUnread(rep.Book, l.Pin.Parts); why != nil {
		return fmt.Errorf("%w: rule %s gives a path gragas cannot read: %w; fix it in the rulebook", ErrNotReady, rule, why)
	}
	return nil
}

// checkProject holds the project l was loaded from (project.Load) to the
// bindings of the rulebook its pin names. The parts and kinds are the
// pin's, and a part or a kind the book lacks, or a book with no rule, is
// ErrNotReady: nothing can be judged against it. The project's units are the
// pin's folder and each package with a manifest (projectUnits), and a
// manifest that widens the pin is ErrNotReady too. The bindings are the rung 0
// (tool, key) ones of the active and trial rules in scope in a unit
// (project.Scope.Applies), and a rule an exemption lifts in a unit is a line
// of Exempt; each tool's config files are judged against the bindings of the
// units they govern (checkConfigs), then the tier contract and the
// exemptions, then the names, the tracked files and the counts (repoChecks).
// It writes no file, and runs no tool but the git behind the ask's History. A
// tool the check was to ask and could not vouch for ends the run in the error
// it is (the run's Halt).
//
// It reads nothing of the old engine: not the old Loaded, not .gragas/parts.
func checkProject(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.ProjectCheck, error) {
	rep, err := pinnedBook(ctx, p, l, ask.NamesFile)
	if err != nil {
		return model.ProjectCheck{}, err
	}
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return model.ProjectCheck{}, fmt.Errorf("open the project to read: %w", err)
	}
	date := ""
	if ask.Today != nil {
		date = ask.Today()
	}
	units, walked, err := projectUnits(ctx, p.Tree, repo, l, ask)
	if err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	sc := scopeBook(rep.Book, units, l.Pin.Kinds)
	bs := sc.all
	out := model.ProjectCheck{Findings: []model.GateFinding{}, Exempt: slices.Clone(sc.exempt), NotChecked: []model.NotChecked{}}
	if out.Exempt == nil {
		out.Exempt = []string{}
	}
	out.NotChecked = append(out.NotChecked, unitRows(sc, l.PinPath, walked)...)
	var halt error

	tool := audit.Result{}
	sources := sourcesOf(ask.Readers.Rows)
	switch {
	case ask.Readers.Refused != "":
		out.NotChecked = append(out.NotChecked, unjudgedTools(bs, nil, "the tool configs were not checked: "+ask.Readers.Refused)...)
	default:
		var rows []model.NotChecked
		tool, rows = checkConfigs(ctx, p.Tree, l, audit.Input{
			Repo: repo, Sources: sources, Exempt: liveRows(repo, date),
			ExemptAt: liveRowsAt(repo, date), Entries: ask.Plugins.entries(rep.Book.Identity.Tested), TOML: audit.TOML(ask.TOML),
		}, units, sc)
		halt = tool.Halt
		out.NotChecked = append(out.NotChecked, rows...)
		out.NotChecked = append(out.NotChecked, unjudgedTools(bs, sources, "no reader is held for this tool, so its rules were not checked")...)
	}
	if len(bs) == 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "no rule of the pinned parts binds a tool, so no tool config was judged"})
	}
	for _, f := range tool.Findings {
		cf := ConfigFinding(f)
		out.Findings = append(out.Findings, gateFinding(model.GateToolConfig, cf.where(), cf.File, cf.Line, f.Rule+" ("+f.Tool+" "+f.Key+"): "+f.Missing, "set "+f.Key+" in "+f.File+" as the rule says"))
	}
	for _, e := range tool.Exempt {
		out.Exempt = append(out.Exempt, ConfigExempt{ConfigFinding(e.Finding), e.Until}.String())
	}
	for _, n := range tool.NotChecked {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Tool: n.Tool, Bindings: countOf(bs, n.Tool), Msg: ConfigNotChecked(n).String()})
	}

	tiers := audit.Result{}
	switch {
	case ask.Tiers.Refused != "":
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the tier contract was not checked: " + ask.Tiers.Refused})
	case ask.Tiers.Count() == 0:
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the tier contract was not checked: no tier table is held"})
	default:
		tiers = audit.CheckTiers(audit.TierInput{
			Repo: repo, Sources: sources, Tiers: ask.Tiers.table, SystemsFile: SystemsFile,
			Systems: declaredSystems(repo), Exempt: liveRows(repo, date),
		})
		halt = errors.Join(halt, tiers.Halt)
	}
	for _, f := range tiers.Findings {
		cf := ConfigFinding(f)
		out.Findings = append(out.Findings, gateFinding(model.GateTierContract, cf.where(), cf.File, cf.Line, f.Rule+" ("+f.Tool+" "+f.Key+"): "+f.Missing, ""))
	}
	for _, e := range tiers.Exempt {
		out.Exempt = append(out.Exempt, ConfigExempt{ConfigFinding(e.Finding), e.Until}.String())
	}
	for _, n := range tiers.NotChecked {
		// a tool left unjudged ends the run not ready; a row that says one part of a
		// tool judged otherwise was not read (Partial) names no tool, since the rest
		// of it was, and a tier row of no tool at all is held by its message
		row := model.NotChecked{Msg: ConfigNotChecked(n).String()}
		if !n.Partial {
			row.Tool, row.Bindings = n.Tool, countOf(bs, n.Tool)
		}
		out.NotChecked = append(out.NotChecked, row)
	}

	out.Findings = append(out.Findings, exemptionFindings(repo, rep.Book, date)...)
	out.NotChecked = append(out.NotChecked, namesRows(ask.NamesFile, rep.Notices)...)
	out = repoChecks(ctx, p.FileNames, l, rep, repo, ask).AddTo(out)
	return stateChecks(ctx, p.Tree, l, date, ask, out), halt
}

// pinnedBook reads the rulebook the pin of l names, once no run is left open
// in it (refuseOpenRun). A book that cannot judge the project (bookReady) is
// ErrNotReady: nothing can be said against it.
func pinnedBook(ctx context.Context, p port.Ports, l project.Loaded, namesFile string) (BookReport, error) {
	if err := refuseOpenRun(ctx, p, l.Rulebook); err != nil {
		return BookReport{}, err
	}
	rep, err := LoadBookNamed(ctx, p, l.Rulebook, namesFile)
	if err != nil {
		return BookReport{}, err
	}
	if err := bookReady(rep, l); err != nil {
		return BookReport{}, err
	}
	return rep, nil
}

// partsLacking is the parts, in the pin's order, that the book's structure
// does not hold.
func partsLacking(b model.Book, parts []string) []string {
	have := map[string]bool{}
	for _, layer := range b.Structure.Layers {
		for _, part := range layer.Parts {
			have[part.Slug] = true
		}
	}
	var out []string
	for _, p := range parts {
		if !have[p] {
			out = append(out, p)
		}
	}
	return out
}

// unjudgedTools is a row for each tool that has bindings and no source among
// sources, so that no binding is dropped without a word.
func unjudgedTools(bs []audit.Binding, sources []audit.Source, why string) []model.NotChecked {
	var out []model.NotChecked
	seen := map[string]bool{}
	for _, b := range bs {
		if seen[b.Tool] || slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Tool == b.Tool }) {
			continue
		}
		seen[b.Tool] = true
		out = append(out, model.NotChecked{Tool: b.Tool, Bindings: countOf(bs, b.Tool), Msg: b.Tool + ": " + why})
	}
	return out
}

// countOf is how many of the bindings are the tool's.
func countOf(bs []audit.Binding, tool string) int {
	n := 0
	for _, b := range bs {
		if b.Tool == tool {
			n++
		}
	}
	return n
}

// gateFinding is a finding of the project check.
func gateFinding(kind model.GateKind, entity, file string, line int, msg, fix string) model.GateFinding {
	return model.GateFinding{Kind: kind, Entity: entity, Msg: msg, Fix: fix, File: file, Line: line}
}

// statFS is an fs.FS that can be stat'ed, by the FS's own Stat or an open.
type statFS struct{ fs.FS }

func (s statFS) Stat(name string) (fs.FileInfo, error) { return fs.Stat(s.FS, name) }

// exemptionFindings holds the exemptions file to the book's active rules and
// to today. No file is none; a file that cannot be read is a finding.
func exemptionFindings(repo fs.FS, b model.Book, today string) []model.GateFinding {
	data, err := fs.ReadFile(repo, project.ExemptionsFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return []model.GateFinding{gateFinding(model.GateExemption, project.ExemptionsFile, project.ExemptionsFile, 0, project.ExemptionsFile+": cannot be read: "+err.Error(), "")}
	}
	active := map[string]bool{}
	for _, r := range b.Rules {
		if r.Status == model.Active {
			active[string(r.ID)] = true
		}
	}
	var out []model.GateFinding
	for _, f := range project.CheckExemptions(data, active, today, statFS{repo}).Findings {
		out = append(out, gateFinding(model.GateExemption, f.String(), f.Path, f.Line, f.Msg, ""))
	}
	return out
}

// ProjectDoc is the document of check --json below a pin: one document on
// stdout, as the rulebook's check is, with the findings as model.GateFinding
// (a kind, and entity, msg and fix), the sentences of what an exemption
// excuses, and the rows that say something was not checked. Each is a list,
// never null.
type ProjectDoc struct {
	Schema     int                 `json:"schema"`
	Contract   string              `json:"contract"`
	Command    string              `json:"command"`
	Word       string              `json:"word"`
	Findings   []model.GateFinding `json:"findings"`
	Exempt     []string            `json:"exempt"`
	NotChecked []model.NotChecked  `json:"not_checked"`
}

// ProjectDocOf is p as the document of a run that ended on word.
func ProjectDocOf(p model.ProjectCheck, word model.Word) ProjectDoc {
	return ProjectDoc{Schema: CheckSchema, Contract: model.ContractVersion, Command: "check", Word: string(word),
		Findings: append([]model.GateFinding{}, p.Findings...), Exempt: append([]string{}, p.Exempt...),
		NotChecked: append([]model.NotChecked{}, p.NotChecked...)}
}
