package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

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
	// CI is true where the run is a CI's: no merge base is then a finding.
	CI bool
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
	// RunPoint is where in the work this check runs, as its command line names
	// it; "" for a check told none, as at a desk. A recorded run is asked for
	// from its rule's own run point on.
	RunPoint model.RunPoint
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
	l, err := loadProject(ctx, p, ask.NamesFile, start, pinFile)
	if err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if l.Records, err = projectRecords(p, ask.NamesFile, l, ask.Files); err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if l, err = atLock(ctx, p, ask.NamesFile, l, l.Records.Lock); err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if err := heldAtPin(p.Tree, l); err != nil {
		return model.ProjectCheck{}, projectNotReady(maskedRefusal(p.Owned, ask.NamesFile, err))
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
//
// A file of a folder that went away reads as one never written, so an answer
// stands only while the project's folder, as opened before it was judged, and
// the rulebook's, as loaded, are still there; else the run ends on an error.
func checkProject(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.ProjectCheck, *pinnedRelease, error) {
	folder, err := p.Tree.OpenIn(l.Root, l.Folder)
	if err != nil {
		return model.ProjectCheck{}, nil, maskedRefusal(p.Owned, ask.NamesFile, fmt.Errorf("open the project's folder: %w", err))
	}
	out, got, halt := judgeProject(ctx, p, l, ask)
	for _, at := range []struct {
		whose string
		root  model.Root
	}{{"project", folder}, {"rulebook", l.Rulebook}} {
		if _, err := p.Tree.FS(at.root); err != nil {
			return model.ProjectCheck{}, nil, errors.Join(halt, maskedRefusal(p.Owned, ask.NamesFile,
				fmt.Errorf("the %s's folder went away or was replaced while it was checked: %w", at.whose, err)))
		}
	}
	return out, got, halt
}

// judgeProject is checkProject's answer, before the look at the folder.
func judgeProject(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.ProjectCheck, *pinnedRelease, error) {
	rep, got, err := projectBook(ctx, p, l, ask)
	if err != nil {
		return model.ProjectCheck{}, nil, err
	}
	// a release with no bundle holds no content to read its files by: what is
	// read of it from here on is read as it was walked
	p, refused := heldUncontained(p, l, got)
	engineRow, err := engineReady(engineMinimum(rep.Book), ask.Engine, asIs)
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
	out := model.ProjectCheck{Findings: []model.GateFinding{}, Exempt: append([]string{}, sc.exempt...), NotChecked: []model.NotChecked{}}
	out.NotChecked = append(out.NotChecked, unitRows(sc, l.PinPath, walked)...)
	out.NotChecked, out.Nested = append(out.NotChecked, nestedRows(nested, loginsThen(rep.names.Mask))...), nested.Projects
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
	ask.Plugins.Found, ask.Plugins.Plugins = found, maskingPlugins(ask.Plugins.Plugins, rep.names)
	sources := sourcesOf(ask.Readers.Rows)
	// configs are sources and the tools read by their plugin; the tiers read
	// the rows alone.
	configs := sources
	switch {
	case ask.Readers.Refused != "":
		out.NotChecked = append(out.NotChecked, unjudgedTools(bs, nil, "the tool configs were not checked: "+ask.Readers.Refused)...)
	default:
		var rows []model.NotChecked
		show := maskedShown(rep.names)
		tracked := sync.OnceValue(func() audit.TrackedFiles { return trackedFiles(ctx, l.Root, ask.OpenHistory) })
		owned, found, open := ownerChecks(repo, l, bs, tracked, ask.Files.Owners, show)
		out.Findings, out.NotChecked = append(out.Findings, found...), append(out.NotChecked, open...)
		owned, found, open = ownersSinceBase(ctx, l, ask, owned, show)
		out.Findings, out.NotChecked = append(out.Findings, found...), append(out.NotChecked, open...)
		sc.by = pluginTools{book: rep.Book, exempt: liveRows(repo, date), show: show, pinned: l.Pin.Places}
		var said []audit.Source
		var lines []model.NotChecked
		configs, said, lines = sc.by.add(ctx, p.Tree, ask.Plugins, got, bs, sources)
		out.NotChecked = append(out.NotChecked, lines...)
		judge, done := against(ctx, rep.Book, ask.Plugins, show)
		tool, rows = checkConfigs(ctx, p.Tree, l, audit.Input{
			Repo: repo, Follow: followIn(p.Tree, l.Root), Sources: configs, Exempt: liveRows(repo, date),
			ExemptAt: liveRowsAt(repo, date), Entries: ask.Plugins.entries(rep.Book.Identity.Tested, configs), TOML: audit.TOML(ask.TOML),
			Kinds: unitKinds(units), KindsAt: unitKindsAt(units), UnitOf: unitVerdicts(rep.Book, units),
			Weigh: weigh(rep.Book, show), Against: judge, Shown: show, Tracked: tracked(), Owners: owned,
		}, units, sc)
		halt = errors.Join(tool.Halt, done())
		showFiles(&tool, show)
		out.NotChecked = append(out.NotChecked, rows...)
		out.NotChecked = append(out.NotChecked, unjudgedTools(bs, slices.Concat(configs, said), "no reader is held for this tool, so its rules were not checked")...)
	}
	out.NotChecked = append(out.NotChecked, toolRuleRows(rep.Book, units, bs, l.Pin.Parts())...)
	for _, f := range tool.Findings {
		cf := ConfigFinding(f)
		out.Findings = append(out.Findings, ruleFinding(f.Rule, gateFinding(model.GateToolConfig, cf.where(), cf.File, cf.Line, f.Rule+" ("+f.Tool+" "+f.Key+"): "+f.Missing, toolFix(toolKind(configs, f.Tool), f))))
	}
	notJudged(&out, tool)
	for _, e := range tool.Exempt {
		out.Exempt = append(out.Exempt, ConfigExempt{ConfigFinding(e.Finding), e.Until}.String())
	}
	for _, n := range tool.NotChecked {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Tool: n.Tool, Bindings: countOf(bs, n.Tool), Msg: ConfigNotChecked(n).String()})
	}

	tiers := audit.Result{}
	var race audit.RaceRead
	tasksRead := false
	switch {
	case ask.Tiers.Refused != "":
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the tier contract was not checked: " + ask.Tiers.Refused})
	case ask.Tiers.Count() == 0:
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the tier contract was not checked: no tier table is held"})
	default:
		in := audit.TierInput{
			Repo: repo, Sources: sources, Tiers: ask.Tiers.table, SystemsFile: SystemsFile,
			Systems: declaredSystems(repo), Exempt: liveRows(repo, date), CI: ciRuns(repo, rep.names), PushHook: pushHook(repo, rep.names), Say: sayBy(rep.names),
		}
		tiers = audit.CheckTiers(in)
		race, tasksRead = audit.ReadRace(in), true
		halt = errors.Join(halt, tiers.Halt)
	}
	for _, f := range tiers.Findings {
		cf := ConfigFinding(f)
		out.Findings = append(out.Findings, ruleFinding(f.Rule, gateFinding(model.GateTierContract, cf.where(), cf.File, cf.Line, f.Rule+" ("+f.Tool+" "+f.Key+"): "+f.Missing, "mend what this names, or write an exception for the rule with its end day in "+project.ExemptionsFile)))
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

	out.Findings = append(out.Findings, exemptionFindings(repo, rep.Book, date, memberSay(rep.names))...)
	out = waiverChecks(l, ask.Files.Waivers, date, out)
	out = baselineChecks(ctx, p, l, date, ask, out)
	seat := heldSeat(rep.Book, units, ask, ask.Tiers.holdsIn(repo), l.Records.Layout, configs...)
	out = placesRefused(rep.Book, l, rep.listed(), out)
	out = baseChecks(ctx, l, baseRules{rep.Book, seat, heldSeat(rep.Book, units, ask, ask.Tiers.holdsIn(repo), nil, configs...), rep.listed(), rep.names}, ask, out)
	out = toolFileChecks(ctx, p.Tree, l, ask.Plugins, rep.Book.Identity.Tested, out)
	rulebook := atRelease(p.Tree, l.Rulebook, got)
	installed, rows, unread, lost := installedChecks(ctx, rulebook, l, units, ask, rep.Book.Identity.Tested)
	out.Unread = mustHeldBy(rep.Book, bs, unread, liveRows(repo, date))
	if lost != "" {
		installed = append(installed, unheldRules(rep.Book, bs, lost, liveRows(repo, date))...)
	}
	out.Findings, out.NotChecked = append(out.Findings, installed...), append(out.NotChecked, rows...)
	out, unheld := placedChecks(ctx, p, repo, placedCheck{l: l, ask: ask, out: out, read: got, names: rep.names, sources: configs})
	halt = errors.Join(halt, unheld)
	out = agentChecks(ctx, p, l, ask, rep.names, out)
	out.NotChecked = append(out.NotChecked, namesRows(ask.NamesFile, rep.Notices)...)
	ignoring := suppressions{ask.Readers.Rows, rep.Book.Rules, bs, l.Records.Waivers.Waivers, l.Folder, date, loginsThen(rep.names.Mask)}
	var ignored *ignoreLines
	if ignoring.judges() {
		ignored = &ignoreLines{clears: ignoring.clears, binds: ignoring.binds}
	}
	out = repoChecks(ctx, p, l, rep, repo, repoAsk{ask, rulebook, tasksRead, race, nested.Projects, ignored}).AddTo(out)
	out = suppressionChecks(ignoring, ignored, out)
	if err := errors.Join(addRenderings(ctx, p, l, ask, rep.names, &out), addCitations(ctx, p, l, ask, rep, &out)); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	tools := found.states(rep.Book.Identity.Tested)
	out, taken := stateChecks(ctx, p, l, stateRun{date, tools, rep.names}, ask, out)
	out = releaseChecks(l, rep.Book, ask.Files.Lock, tools, taken, out)
	out = oldRecordChecks(p.Tree, l, ask.Files, out)
	out = heldChecks(p.Tree, l, ask, seat, rep.names, out)
	out = recordedChecks(ctx, p.Tree, l, ask, recordedBook{rep.Book, seat, rep.names}, out)
	mask := loginsThen(rep.names.Mask)
	out = baseFound(ctx, l, ask, mask, out)
	out = wiringChecks(ctx, wiredProject{l, ask, repo}, mask, out)
	out = ciTools{rep.Book, bs, sc.by.bound, liveRows(repo, date), l.Records.Waivers.Waivers, date}.check(ctx, wiredProject{l, ask, repo}, mask, out)
	if err := refused(); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	mustOnly(rep.Book, out.Findings)
	showRows(out.NotChecked, maskedShown(rep.names))
	out.Names = rep.names
	return out, got, halt
}
