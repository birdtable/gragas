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
// (heldChecks), then the hook and CI lines init prints (wiringChecks). Of the
// project's files it writes state.json (stateChecks), and CheckProjectAt then
// writes holds.json; outside the project it keeps the explain index, when the
// ask keeps one and the kept index no longer holds (keepIndex). It runs no tool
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

// wordsRows is the row for the words that could not be had, which leaves the
// CI, hook and task files unjudged: the run is then not ready, as for a file
// the tier contract cannot read, since what is not judged is no pass.
func wordsRows(words project.Words) []model.NotChecked {
	why := words.Missing()
	if why == "" {
		return nil
	}
	return []model.NotChecked{{Tool: audit.Program, Contract: true, Msg: "the CI, hook and task files were not judged: " + why}}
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
	ships := checkedList(l, got)
	if err := lockApproved(ctx, p, ask.Plugins.Root, ships); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	keepIndex(ctx, p, l, ask, rep.Book)
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return model.ProjectCheck{}, nil, fmt.Errorf("open the project to read: %w", err)
	}
	date := dateOf(ask.Today)
	units, walked, nested, err := projectUnits(ctx, p, repo, l, ask, project.ImplicationsOf(rep.Book.Vocabulary))
	if err != nil {
		return model.ProjectCheck{}, nil, projectNotReady(err)
	}
	sc := scopeBook(rep.Book, units)
	sc.read = ask.read
	bs := sc.all
	out := model.ProjectCheck{Findings: []model.GateFinding{}, Exempt: append([]string{}, sc.exempt...), NotChecked: []model.NotChecked{}}
	out = publisherChecks(p.Tree, l, got, releaseAtPin(ctx, p, l, ask), loginsThen(rep.names.Mask), out)
	out.NotChecked = append(out.NotChecked, unitRows(sc, units, l.PinPath, walked)...)
	out.Findings = append(out.Findings, noKindFindings(sc, units, l.PinPath)...)
	out.NotChecked, out.Nested = append(out.NotChecked, nestedRows(nested, loginsThen(rep.names.Mask))...), nested.Projects
	out.NotChecked = append(out.NotChecked, linkedFolderRows(ctx, p.Tree, repo, l, ask.OpenHistory)...)
	if out, err = oldManifestChecks(ctx, p, repo, l, ask, out); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	others := unjudgedOthers(ctx, p, ask.Releases, rep.Book, loginsThen(rep.names.Mask))
	out.NotChecked = append(out.NotChecked, bookRows(append([]string{engineRow}, unjudgedLines(others)...)...)...)
	var halt error
	tool := audit.Result{}
	found := &FoundTools{}
	ask.Plugins.Found, ask.Plugins.Plugins = found, maskingPlugins(ask.Plugins.Plugins, rep.names)
	sources := sourcesOf(ask.Readers.Rows)
	// configs are sources and the tools read by their plugin; the tiers read
	// the rows alone.
	configs := sources
	var read []audit.Source
	// gone are the tools only the release names, asked for in no unit
	var gone map[string]bool
	// unopened are the rows of the tools whose plugin could not be asked.
	var unopened []model.NotChecked
	locked := lockedTools(p.Tree, got)
	switch {
	case ask.Readers.Refused != "":
		out.NotChecked = append(out.NotChecked, unjudgedTools(bs, nil, "the tool configs were not checked: "+ask.Readers.Refused)...)
	default:
		var rows []model.NotChecked
		show := maskedShown(rep.names)
		tracked := sync.OnceValue(func() audit.TrackedFiles { return trackedFiles(ctx, l.Root, ask.OpenHistory) })
		owned, found, open := ownerChecks(repo, l, bs, tracked, ask.Files.Owners, show)
		out.Findings, out.NotChecked = append(out.Findings, found...), append(out.NotChecked, open...)
		owned, found, open = ownersSinceBase(ctx, l, ask, owned, rep.names)
		out.Findings, out.NotChecked = append(out.Findings, found...), append(out.NotChecked, open...)
		sc.by = pluginTools{book: rep.Book, bundles: p.Bundles, exempt: liveRows(repo, date), show: show, pinned: l.Pin.Places}
		var said []audit.Source
		reading := ask.Plugins.sharingReads(ctx)
		sc.shared = reading.shared
		configs, said, unopened = sc.by.add(ctx, p.Tree, reading, got, bs, sources)
		reading.shared.name(configs)
		judge, done := against(ctx, rep.Book, ask.Plugins, show)
		// a plugin of another language need not be installed: the release says
		// its config files' names. An installed one that fails stops them all
		absent, bad := absentManifests(p.Tree, got, sc.by.bound, sc.by.broken)
		named, added := withReleased(absent, configs)
		asked, others := ofOtherParts(rep.Book, units, sc, named, configIn(repo),
			signsOf(rep.Book.Signs, tracked, units, nested.Projects, readManifests(p.Dependencies, l.Root)))
		gone = droppedEverywhere(added, sc, asked)
		out.NotChecked = append(out.NotChecked, unopened...)
		out.NotChecked = append(out.NotChecked, refusedRows(bad, bs)...)
		out.NotChecked = append(out.NotChecked, others...)
		tool, rows = checkConfigs(ctx, p.Tree, l, audit.Input{
			Repo: repo, Follow: followIn(p.Tree, l.Root), Sources: configs, Exempt: liveRows(repo, date),
			ExemptAt: liveRowsAt(repo, date), Entries: reading.entries(rep.Book.Identity.Tested, configs), TOML: audit.TOML(ask.TOML),
			Kinds: unitKinds(units), KindsAt: unitKindsAt(units), UnitOf: unitVerdicts(rep.Book, units),
			Weigh: weigh(rep.Book, show), Against: judge, Shown: show, Tracked: tracked(), Owners: owned,
		}, units, asked)
		halt = errors.Join(tool.Halt, done())
		out.NotChecked = append(out.NotChecked, unfollowedParts(l, p.Dependencies, rep.Book.Signs, tracked(), show)...)
		showFiles(&tool, show)
		read = slices.Concat(configs, said)
		rows = append(rows, unjudgedTools(notByContract(bs), read, "no reader is held for this tool, so its rules were not checked")...)
		out.NotChecked = append(out.NotChecked, leftTools(rep.Book, bs, read, locked, sc.by.bound, rows)...)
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
	out.NotChecked = append(out.NotChecked, leftTools(rep.Book, bs, read, locked, sc.by.bound, auditRows(bs, tool.NotChecked))...)
	out.NotChecked = slices.DeleteFunc(out.NotChecked, func(n model.NotChecked) bool {
		return n.Left == nil && n.Bindings > 0 && gone[n.Tool]
	})

	words := ask.Readers.Words.read
	out.NotChecked = append(out.NotChecked, wordsRows(words)...)
	tiers := audit.Result{}
	var race audit.RaceRead
	tasksRead := false
	// unjudged is why the tier contract was not judged, "" where it was
	var unjudged string
	switch {
	case ask.Tiers.Refused != "":
		unjudged = ask.Tiers.Refused
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the tier contract was not checked: " + ask.Tiers.Refused})
	case words.Missing() != "":
		unjudged = words.Missing()
	case ask.Tiers.Count() == 0:
		unjudged = "no tier table is held"
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the tier contract was not checked: no tier table is held"})
	default:
		in := audit.TierInput{
			Repo: repo, Sources: sources, Tiers: ask.Tiers.table, SystemsFile: SystemsFile,
			Systems: declaredSystems(repo), Exempt: liveRows(repo, date), CI: ciRuns(words, repo, rep.names), PushHook: pushHook(repo, rep.names), Say: sayBy(rep.names),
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
			unjudged = ConfigNotChecked(n).String()
			row.Tool, row.Bindings, row.Contract = n.Tool, countOf(bs, n.Tool), true
		}
		out.NotChecked = append(out.NotChecked, row)
	}
	// holds is whether the contract was judged and holds a rule
	holds := func(string) bool { return false }
	if unjudged == "" {
		holds = ask.Tiers.holdsIn(repo)
	}
	// with the readers refused every binding is already said
	switch {
	case ask.Readers.Refused != "":
	case unjudged != "":
		out.NotChecked = append(out.NotChecked, contractRows(bs, unjudged)...)
	default:
		out.NotChecked = append(out.NotChecked, uncitedRows(bs, ask.Tiers.table.Cites)...)
	}

	out.Findings = append(out.Findings, exemptionFindings(repo, rep.Book, date, memberSay(rep.names))...)
	out = waiverChecks(l, ask.Files.Waivers, date, out)
	out = baselineChecks(ctx, p, l, date, ask, out)
	seat := heldSeat(rep.Book, units, ask, ask.Tiers.holdsIn(repo), l.Records.Layout, configs...)
	out = placesRefused(rep.Book, l, rep.listed(), out)
	out = baseChecks(ctx, l, baseRules{rep.Book, seat, heldSeat(rep.Book, units, ask, ask.Tiers.holdsIn(repo), nil, configs...), rep.listed(), rep.names}, ask, out)
	out = toolFileChecks(ctx, p.Tree, l, ask.Plugins, rep.Book.Identity.Tested, out)
	rulebook := atRelease(p.Tree, l.Rulebook, got)
	byDigest := len(out.Findings)
	installed, rows, unread, lost := installedChecks(ctx, rulebook, l, units, ask, rep.Book.Identity.Tested)
	out.Unread = mustHeldBy(rep.Book, bs, unread, liveRows(repo, date))
	if lost != "" {
		installed = append(installed, unheldRules(rep.Book, bs, lost, liveRows(repo, date))...)
	}
	out.Findings, out.NotChecked = append(out.Findings, installed...), append(out.NotChecked, rows...)
	var hooks []model.WiringLine
	rulesOf := func(tool string) (int, []model.RuleID) {
		return countOf(bs, tool), mustHeldBy(rep.Book, bs, []string{tool}, liveRows(repo, date))
	}
	out, unheld := placedChecks(ctx, p, repo, placedCheck{l: l, ask: ask, out: out, read: got, names: rep.names, sources: configs, units: units, hooks: &hooks, rulesOf: rulesOf})
	halt = errors.Join(halt, maskedRefusal(p.Owned, ask.NamesFile, unheld))
	out = agentChecks(ctx, p, l, ask, rep.names, out)
	ruleByDigest(out.Findings[byDigest:], repoRules(rep.Book, l.Pin.Parts()))
	pkg, stopped := packageChecks(ctx, p.Tree, l, ask.Files.Lock, rep.names)
	out.Findings, halt = append(out.Findings, pkg...), errors.Join(halt, stopped)
	out.NotChecked = append(out.NotChecked, namesRows(ask.NamesFile, rep.Notices)...)
	ignoring := suppressions{ask.Readers.Rows, rep.Book.Rules, bs, l.Records.Waivers.Waivers, l.Folder, date, loginsThen(rep.names.Mask), unitVerdicts(rep.Book, units)}
	var ignored *ignoreLines
	if ignoring.judges() {
		ignored = &ignoreLines{clears: ignoring.clears, binds: ignoring.binds}
	}
	repoFound := repoChecks(ctx, p, l, rep, repo, repoAsk{ask, rulebook, tasksRead, race, nested.Projects, ignored})
	out = repoFound.AddTo(out)
	out = suppressionChecks(ignoring, ignored, out)
	if err := errors.Join(addRenderings(ctx, p, l, ask, rep.names, &out), addCitations(ctx, p, l, ask, rep, &out)); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	tools := found.states(rep.Book.Identity.Tested)
	out, taken := stateChecks(ctx, p, l, stateRun{date, tools, rep.names}, ask, out)
	out = releaseChecks(l, rep.Book, ask.Files.Lock, tools, taken, out)
	out = oldRecordChecks(p.Tree, l, ask.Files, out)
	out = heldChecks(p.Tree, l, ask, seat, rep.names, out)
	out, partly := recordedChecks(ctx, p.Tree, l, ask, recordedBook{rep.Book, seat, rep.names}, out)
	mask := loginsThen(rep.names.Mask)
	out = baseFound(ctx, l, ask, mask, out)
	out = wiringChecks(ctx, wiredProject{l, ask, repo}, hooks, mask, out)
	out = ciApprovalChecks(repo, l, ships, ask.Tiers, mask, out)
	out = ciTools{rep.Book, bs, sc.by.inCI, liveRows(repo, date), l.Records.Waivers.Waivers, date, rulebook.words()}.check(ctx, wiredProject{l, ask, repo}, mask, out)
	if err := refused(); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	out.Holds = holdsRecord(l, holdsFrom{book: rep.Book, units: units, judged: tool.Judged, contract: holds, unread: out.Unread, refused: ask.Readers.Refused, unopened: unopened, held: out.ProjectChecks, repo: repoFound, recorded: out.Recorded, partly: partly, date: date, mask: mask, others: others})
	mustOnly(rep.Book, out.Findings)
	showRows(out.NotChecked, maskedShown(rep.names))
	out.Names = rep.names
	return out, got, halt
}
