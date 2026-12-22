package coreapi

import (
	"context"
	"errors"
	"fmt"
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
	// WithdrawnDays is the last fetch's age past which the list is read again.
	WithdrawnDays int
	// Kept is where the explain index is kept; its zero value keeps none.
	Kept Kept
	// Releases is the releases cache a book's parent is read from, to resolve
	// the chain the explain index keeps its preset of.
	Releases       Releases
	start, pinFile string // where the pin was found from, to make exports again
	// Engine is this build's version, as the build recorded it; "" when it
	// recorded none. A pinned release's engine minimum is held to it.
	Engine string
	// Line makes the wiring's command lines, as init's; nil says them in words.
	Line LineMaker
}

// CheckProjectAt finds the project the working folder start is in, with the
// pin at pinFile, and checks it (project.Load, then CheckProject) at the
// release its lock names (project.AtLock, S14): until an upgrade's yes, a pin
// bumped past the lock changes nothing the check judges. A project that is not
// there to load (no repository, a source not there), a pin that is refused, a
// pin newer than this gragas reads, a lock's release the cache does not hold,
// and a cached copy the lock's digest does not hold, at the lock's release or
// at the pin's own where the lock holds it (heldAtPin), are each ErrNotReady,
// in the project's own words: the caller ends the run on not ready.
func CheckProjectAt(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.ProjectCheck, error) {
	l, err := project.Load(ctx, p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, start, pinFile)
	if err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if l.Records, err = project.ReadRecords(p.Tree, l, project.Names(ask.Files)); err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if l, err = project.AtLock(ctx, p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, l.Records.Lock, heldToLock(p.Tree, l.Records.Lock)); err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if err := heldAtPin(p.Tree, l); err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	ask.start, ask.pinFile = start, pinFile
	out, got, err := checkProject(ctx, p, l, ask)
	if err != nil {
		return out, err
	}
	if w := movedTagWarning(l, got); w != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: w})
	}
	return out, nil
}

// movedTagWarning is the warning that the tag of the release the lock holds
// names another commit than the lock keeps, "" when it does not, when the
// lock holds no commit, or when no release was read from a bundle (got nil: a
// folder pin, or a release with none). got is the copy the check read and
// verified, with the lock's commit in the want (heldAtLock). The fingerprint
// still holds the release, so this warns and ends nothing.
func movedTagWarning(l project.Loaded, got *pinnedRelease) string {
	if got == nil || got.moved == nil {
		return ""
	}
	return fmt.Sprintf("warning: the tag for %s moved: the lock holds it at %s and it names %s now; the content hash still holds, so the release is the same one", l.Pin.Version, got.moved.Locked, got.moved.Now)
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
	if lacking := partsLacking(rep.Book, l.Pin.Parts()); len(lacking) > 0 {
		return fmt.Errorf("%w: %s names %s, which the rulebook does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if lacking := kindsLacking(rep.Book, l.Pin.Kinds()); len(lacking) > 0 {
		return fmt.Errorf("%w: %s declares the kind %s, which the rulebook's structure does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if rule, why := globsUnread(rep.Book, l.Pin.Parts()); why != nil {
		return fmt.Errorf("%w: rule %s gives a path gragas cannot read: %w; fix it in the rulebook", ErrNotReady, rule, why)
	}
	return nil
}

// dateOf is the day today names, "" with no clock.
func dateOf(today func() string) string {
	if today == nil {
		return ""
	}
	return today()
}

// checkProject holds the project l was loaded from (project.Load) to the
// bindings of the rulebook its pin names, once projectBook finds it ready. The
// project's units are the pin's folder and each package with a manifest
// (projectUnits), and a manifest that widens the pin is ErrNotReady. The
// bindings are the rung 0 (tool, key) ones of the active and trial rules in
// scope in a unit (project.Scope.Applies), and a rule an exemption lifts in a
// unit is a line of Exempt; each tool's config files are judged against the
// bindings of the units they govern (checkConfigs), then the tier contract,
// the exemptions, the waivers (waiverChecks), the baselines (baselineChecks),
// the installed files (installedChecks), then the names, the tracked files and the counts
// (repoChecks), the state, the release and the project's own checks
// (heldChecks), then the hook and CI lines init prints (wiringChecks). The one file it writes is the explain index, when the ask
// keeps one and the kept index no longer holds (keepIndex). It runs no tool
// but the git behind the ask's History. A tool the check was to ask and could
// not vouch for ends the run in the error it is (the run's Halt).
// It reads nothing of the old engine: not the old Loaded, not .gragas/parts.
//
// The pinned release is read and verified once, by projectBook, and that copy
// is returned: nil where the book was read from source files.
func checkProject(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.ProjectCheck, *pinnedRelease, error) {
	rep, got, err := projectBook(ctx, p, l, ask)
	if err != nil {
		return model.ProjectCheck{}, nil, err
	}
	// a release with no bundle holds no content to read its files by: what is
	// read of it from here on is read as it was walked
	p, refused := heldUncontained(p, l, got)
	engineRow, err := engineReady(rep.Book, ask.Engine)
	if err != nil {
		return model.ProjectCheck{}, nil, err
	}
	keepIndex(ctx, p, l, ask, rep.Book)
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return model.ProjectCheck{}, nil, fmt.Errorf("open the project to read: %w", err)
	}
	date := dateOf(ask.Today)
	units, walked, nested, err := projectUnits(ctx, p, repo, l, ask)
	if err != nil {
		return model.ProjectCheck{}, nil, projectNotReady(err)
	}
	sc := scopeBook(rep.Book, units, l.Pin.Kinds())
	bs := sc.all
	out := model.ProjectCheck{Findings: []model.GateFinding{}, Exempt: slices.Clone(sc.exempt), NotChecked: []model.NotChecked{}}
	if out.Exempt == nil {
		out.Exempt = []string{}
	}
	out.NotChecked = append(out.NotChecked, unitRows(sc, l.PinPath, walked)...)
	out.NotChecked, out.Nested = append(out.NotChecked, nestedRows(nested)...), nested.Projects
	out.NotChecked = append(out.NotChecked, linkedFolderRows(ctx, p.Tree, repo, l, ask.OpenHistory)...)
	if out, err = oldManifestChecks(ctx, p, repo, l, ask, out); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	if engineRow != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: engineRow})
	}
	var halt error

	tool := audit.Result{}
	found := &FoundTools{}
	ask.Plugins.Found = found
	sources := sourcesOf(ask.Readers.Rows)
	switch {
	case ask.Readers.Refused != "":
		out.NotChecked = append(out.NotChecked, unjudgedTools(bs, nil, "the tool configs were not checked: "+ask.Readers.Refused)...)
	default:
		var rows []model.NotChecked
		tool, rows = checkConfigs(ctx, p.Tree, l, audit.Input{
			Repo: repo, Sources: sources, Exempt: liveRows(repo, date),
			ExemptAt: liveRowsAt(repo, date), Entries: ask.Plugins.entries(rep.Book.Identity.Tested, sources), TOML: audit.TOML(ask.TOML),
			Kinds: unitKinds(units), KindsAt: unitKindsAt(units), UnitOf: unitVerdicts(rep.Book, units),
			Weigh: weigh(rep.Book),
		}, units, sc)
		halt = tool.Halt
		out.NotChecked = append(out.NotChecked, rows...)
		out.NotChecked = append(out.NotChecked, unjudgedTools(bs, sources, "no reader is held for this tool, so its rules were not checked")...)
	}
	if len(bs) == 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: noneBinds(l.Pin.Parts()) + " binds a tool, so no tool config was judged"})
	}
	for _, f := range tool.Findings {
		cf := ConfigFinding(f)
		out.Findings = append(out.Findings, gateFinding(model.GateToolConfig, cf.where(), cf.File, cf.Line, f.Rule+" ("+f.Tool+" "+f.Key+"): "+f.Missing, toolFix(toolKind(sources, f.Tool), f)))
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
			row.Tool, row.Bindings, row.Contract = n.Tool, countOf(bs, n.Tool), true
		}
		out.NotChecked = append(out.NotChecked, row)
	}

	out.Findings = append(out.Findings, exemptionFindings(repo, rep.Book, date)...)
	out = waiverChecks(l, ask.Files.Waivers, date, out)
	out = baselineChecks(ctx, l, ask.Files.Baselines, date, ask, out)
	out = toolFileChecks(ctx, p.Tree, l, ask.Plugins, rep.Book.Identity.Tested, out)
	rulebook := atRelease(p.Tree, l.Rulebook, got)
	installed, rows := installedChecks(ctx, rulebook, l, units, ask, rep.Book.Identity.Tested)
	out.Findings, out.NotChecked = append(out.Findings, installed...), append(out.NotChecked, rows...)
	out, unheld := placedChecks(ctx, p, repo, placedCheck{l: l, ask: ask, out: out, read: got})
	halt = errors.Join(halt, unheld)
	out.NotChecked = append(out.NotChecked, namesRows(ask.NamesFile, rep.Notices)...)
	out = repoChecks(ctx, p, l, rep, repo, repoAsk{ask, rulebook}).AddTo(out)
	if err := addRenderings(ctx, p, l, ask, rep.names, &out); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	tools := found.states(rep.Book.Identity.Tested)
	out, taken := stateChecks(ctx, p, l, stateRun{date, tools}, ask, out)
	out = releaseChecks(l, rep.Book, ask.Files.Lock, tools, taken, out)
	out = oldRecordChecks(p.Tree, l, ask.Files, out)
	out = heldChecks(p.Tree, l, ask, rep.Book, units, out)
	out = wiringChecks(repo, l.Folder, ask.Tiers, out)
	if err := refused(); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	return out, got, halt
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
