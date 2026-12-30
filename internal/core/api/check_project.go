package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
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
// the exemptions, the skips (skipChecks), the baselines (baselineChecks),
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
	rep.Book = toldBook(ctx, ask.Plugins.Plugins, ask.Plugins.Root, rep.Book)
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
	l.Pin.Skips = project.SkipsByRuleID(l.Pin.Skips, rep.Book.Rules)
	sc := scopeBook(rep.Book, units)
	sc.read = ask.read
	bs := sc.all
	out := model.ProjectCheck{Findings: []model.GateFinding{}, Exempt: append([]string{}, sc.exempt...), NotChecked: []model.NotChecked{}}
	out = publisherChecks(p.Tree, l, got, releaseAtPin(ctx, p, l, ask), loginsThen(rep.names.Mask), out)
	out.NotChecked = append(out.NotChecked, unitRows(sc, units, l.PinPath, walked)...)
	out.NotChecked = append(out.NotChecked, baseLeftOutRows(rep.Book.Structure, l)...)
	out.NotChecked = append(out.NotChecked, narrowedRows(project.ScopeFrom(l.Pin.Tags).Implying(project.ImplicationsOf(rep.Book.Vocabulary)), units, loginsThen(rep.names.Mask))...)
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
	// gone are the tools of other parts than every unit's, asked for in none
	var gone map[string]bool
	// unopened are the rows of the tools whose plugin could not be asked.
	var unopened []model.NotChecked
	locked := lockedTools(p.Tree, got)
	tracked := sync.OnceValue(func() audit.TrackedFiles { return trackedFiles(ctx, l.Root, ask.OpenHistory) })
	followed := judgedIn(units, rep.Book.Rules)
	switch {
	case ask.Readers.Refused != "":
		out.NotChecked = append(out.NotChecked, unjudgedTools(bs, nil, "the tool configs were not checked: "+ask.Readers.Refused)...)
	default:
		var rows []model.NotChecked
		show := maskedShown(rep.names)
		owned, found, open := ownerChecks(repo, l, bs, tracked, ask.Files.Owners, show)
		out.Findings, out.NotChecked = append(out.Findings, found...), append(out.NotChecked, open...)
		owned, found, open = ownersSinceBase(ctx, l, ask, owned, rep.names)
		out.Findings, out.NotChecked = append(out.Findings, found...), append(out.NotChecked, open...)
		sc.by = pluginTools{book: rep.Book, bundles: p.Bundles, exempt: liveRowsAt(repo, date), show: show, pinned: l.Pin.Places, judged: followed}
		var said []audit.Source
		reading := ask.Plugins.sharingReads(ctx)
		sc.shared = reading.shared
		configs, said, unopened = sc.by.add(ctx, p.Tree, reading, got, bs, sources)
		reading.shared.name(configs)
		judge, done := against(ctx, rep.Book, ask.Plugins, show, followed)
		// a plugin of another language need not be installed: the release says
		// its config files' names. An installed one that fails stops them all
		absent, bad := absentManifests(p.Tree, got, sc.by.bound, sc.by.broken)
		named, _ := withReleased(absent, configs)
		asked, others := ofOtherParts(rep.Book, units, sc, named, partsLook{
			configured: configIn(repo), noPlugin: noPluginOf(locked, sc.by.installed),
			signs: signsOf(rep.Book.Signs, l.Folder, tracked, units, nested.Projects, readManifests(p.Dependencies, l.Root, l.Folder)),
		})
		gone = droppedEverywhere(everyTool(sc), sc, asked)
		out.NotChecked = append(out.NotChecked, unopened...)
		out.NotChecked = append(out.NotChecked, refusedRows(bad, bs)...)
		out.NotChecked = append(out.NotChecked, others...)
		tool, rows = checkConfigs(ctx, p.Tree, l, audit.Input{
			Repo: repo, Follow: followIn(p.Tree, l.Root), Sources: configs, Exempt: liveRowsAt(repo, date),
			ExemptAt: liveRowsNamed(repo, date), Entries: reading.entries(rep.Book.Identity.Tested, configs), TOML: audit.TOML(ask.TOML),
			Kinds: unitKinds(units), KindsAt: unitKindsAt(units), UnitOf: unitVerdicts(rep.Book, units),
			Weigh: weigh(rep.Book, show, followed), Against: judge, Shown: show, Tracked: tracked(), Owners: owned,
		}, units, asked)
		halt = errors.Join(tool.Halt, done())
		out.NotChecked = append(out.NotChecked, unfollowedTags(l, rep.Book, p.Dependencies, tracked(), show, ask.Line)...)
		showFiles(&tool, show)
		read = slices.Concat(configs, said)
		rows = append(rows, unjudgedTools(notByContract(bs), read, noReader(ask))...)
		out.NotChecked = append(out.NotChecked, leftTools(rep.Book, bs, read, locked, sc.by.bound, rows)...)
	}
	out.NotChecked = append(out.NotChecked, toolRuleRows(rep.Book, units, bs, l.Pin.Parts())...)
	// a rule a skip leaves out of the whole project is judged by nothing; skipChecks lists the skip
	skipped := orSkipped(noRow, l.Pin.Skips, date)
	toolFound := func(f audit.Finding) model.GateFinding {
		cf := ConfigFinding(f)
		return ruleFinding(f.Rule, gateFinding(model.GateToolConfig, cf.where(), cf.File, cf.Line, f.Rule+" ("+strings.TrimSpace(f.Tool+" "+f.Key)+"): "+f.Missing, toolFix(toolKind(configs, f.Tool), f)))
	}
	for _, f := range tool.Findings {
		if _, ok := skipped(f.Rule); !ok {
			out.Findings = append(out.Findings, toolFound(f))
		}
	}
	notJudged(&out, tool)
	clears := wholeClears(repo, date)
	mustOf := func(tool string) []model.RuleID {
		return mustHeldBy(rep.Book, bs, []string{tool}, orSkipped(rowOf(clears), l.Pin.Skips, date))
	}
	for _, e := range tool.Exempt {
		out.Exempt = append(out.Exempt, ConfigExempt{ConfigFinding(e.Finding), e.Until}.String())
	}
	out.NotChecked = append(out.NotChecked, leftTools(rep.Book, bs, read, locked, sc.by.bound, auditRows(bs, tool.NotChecked, mustOf))...)
	out.NotChecked = append(askedNowhere(out.NotChecked, gone), sc.by.leftUnnamed(unopened, gone)...)

	words := ask.Readers.Words.read
	out.NotChecked = append(out.NotChecked, wordsRows(words)...)
	judged := tierInput{repo: repo, ask: ask, words: words, sources: sources, date: date, names: rep.names, atBase: workflowsAtBase(ctx, l, ask)}.judge()
	out.NotChecked = append(out.NotChecked, judged.rows...)
	halt = errors.Join(halt, judged.result.Halt)
	out, holds := judged.addTo(out, repo, ask, bs, l.Pin.Parts())
	out.Findings = append(out.Findings, exemptionFindings(repo, rep.Book, date, memberSay(rep.names))...)
	out.Findings = append(out.Findings, oldShared(repo)...)
	out = skipChecks(l, rep.Book.Rules, date, out)
	out = baselineChecks(ctx, p, l, date, ask, out)
	seat := heldSeat(l, rep.Book, units, ask, ask.Tiers.holdsIn(repo), configs...)
	unlaid := l // as the base would seat it, with no layout of the project's own
	unlaid.Records.Layout = nil
	out = placesRefused(rep.Book, l, rep.listed(), out)
	out = baseChecks(ctx, l, baseRules{rep.Book, seat, heldSeat(unlaid, rep.Book, units, ask, ask.Tiers.holdsIn(repo), configs...), rep.listed(), rep.names}, ask, out)
	out = toolFileChecks(ctx, p.Tree, l, ask.Plugins, rep.Book.Identity.Tested, out)
	rulebook := atRelease(p.Tree, l.Rulebook, got)
	byDigest := len(out.Findings)
	copies := readInstalled(ctx, rulebook, l, ask, rep.Book.Identity.Tested)
	installed, rows, unread, lost := installedChecks(l, units, copies)
	installed = append(installed, copies.notHeldRuns(toolsInPlay(askedOf(bs, gone)))...)
	// a skip of the whole project is said by skipChecks, a row by cleared
	var unreadExempt, lostExempt []string
	out.Unread = slices.DeleteFunc(mustHeldBy(rep.Book, bs, unread, skipped), func(id model.RuleID) (ok bool) {
		unreadExempt, ok = cleared(unreadExempt, id, clears)
		return ok
	})
	out.NotChecked = append(out.NotChecked, unbuiltRows(rep.Book, bs, unread, out.Unread, copies.lock.ReleaseVersion())...)
	if lost != "" {
		installed = append(installed, slices.DeleteFunc(unheldRules(rep.Book, bs, lost, skipped), func(f model.GateFinding) (ok bool) {
			lostExempt, ok = cleared(lostExempt, model.RuleID(f.Rule), clears)
			return ok
		})...)
	}
	out.Exempt = append(out.Exempt, slices.Concat(unreadExempt, lostExempt)...)
	out.Findings, out.NotChecked = append(out.Findings, installed...), append(out.NotChecked, placeSaidOnce(out.NotChecked, rows)...)
	var hooks []model.WiringLine
	rulesOf := func(tool string) (int, []model.RuleID) {
		return countOf(bs, tool), mustOf(tool)
	}
	bare, stricter, recorded := map[string]bareBuild{}, map[builtEntry]bool{}, map[builtEntry]bool{}
	off := map[string]bool{} // the tools built to no file, which CI is asked no command of
	onDisk := judgedAt(ctx, p.Tree, l.Root, ask.OpenHistory)
	out, unheld := placedChecks(ctx, p, repo, placedCheck{judged: onDisk, bare: bare, stricter: stricter, recorded: recorded, boundKeys: keysBound(bs), judgedEntries: tool.Judged, l: l, ask: ask, out: out, read: got, names: rep.names, sources: configs, units: units, hooks: &hooks, rulesOf: rulesOf, tracked: tracked, off: off})
	halt = errors.Join(halt, maskedRefusal(p.Owned, ask.NamesFile, unheld))
	out = agentChecks(ctx, p, l, ask, rep.names, out)
	ruleByDigest(out.Findings[byDigest:], repoRules(rep.Book, l.Pin.Parts()))
	out.Findings = ownDifferences(out.Findings, &tool, stricter, toolFound)
	listRecorded(out.Findings, tool.Findings, recorded, toolFound)
	pkg, stopped := packageChecks(ctx, p.Tree, l, ask.Files.Lock, rep.names)
	out.Findings, halt = append(out.Findings, pkg...), errors.Join(halt, stopped)
	out.NotChecked = append(out.NotChecked, namesRows(ask.NamesFile, rep.Notices)...)
	ignoring := suppressions{ask.Readers.Rows, rep.Book.Rules, bs, l.Pin.Skips, l.Folder, date, loginsThen(rep.names.Mask), unitVerdicts(rep.Book, units)}
	var ignored *ignoreLines
	if ignoring.judges() {
		ignored = &ignoreLines{clears: ignoring.clears, binds: ignoring.binds}
	}
	repoFound := repoChecks(ctx, p, l, rep, repo, repoAsk{ask, rulebook, judged.tasksRead, judged.race, nested.Projects, ignored, bare, orSkipped(rowOf(clears), l.Pin.Skips, date)})
	out = repoFound.AddTo(out)
	out = suppressionChecks(ignoring, ignored, out)
	out = skipPathChecks(repo, l, rep.Book.Rules, excused{date, ignoring.fingerprinted(ignored)}, heldBefore(ctx, l, ask, maskedShown(rep.names)), out)
	if err := errors.Join(addRenderings(ctx, p, l, ask, rep.names, &out), addCitations(ctx, p, l, ask, rep, &out)); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	tools := found.states(rep.Book.Identity.Tested)
	out, taken := stateChecks(ctx, p, l, stateRun{date, tools, rep.names}, ask, out)
	out = releaseChecks(l, rep.Book, ask.Files.Lock, tools, taken, out)
	out, outside := versionChecks(p.Tree, l.Root, versionLook{units: units, inUnit: sc.inUnit, gone: gone, opened: copies.opened, found: tools, pinPath: l.PinPath, show: maskedShown(rep.names), rulesOf: rulesOf}, out)
	for _, id := range mustHeldBy(rep.Book, bs, outside, orSkipped(noRow, l.Pin.Skips, date)) {
		out.Exempt, _ = cleared(out.Exempt, id, clears)
	}
	out = oldRecordChecks(p.Tree, l, ask.Files, out)
	out = heldChecks(p.Tree, l, ask, seat, rep.names, out)
	systems, err := runSystems(p.Assets, rep.Book)
	if err != nil {
		return model.ProjectCheck{}, nil, err
	}
	out, partly := recordedChecks(ctx, p.Tree, l, ask, recordedBook{rep.Book, seat, rep.names, systems}, out)
	mask := loginsThen(rep.names.Mask)
	out = baseFound(ctx, l, ask, mask, out)
	out = wiringChecks(ctx, wiredProject{l, ask, repo}, hooks, mask, out)
	out = ciApprovalChecks(repo, l, ships, ask.Tiers, mask, out)
	stood := map[model.RuleID]string{}
	inCI, wired := ciTools{rep.Book, askedOf(bs, gone), sc.by.inCI, stood, rowOf(clears), l.Pin.Skips, date, rulebook.words(), copies.notHeldRuns, gone, rulebook.manifestsOf, onDisk, off}, wiredProject{l, ask, repo}
	out = inCI.check(ctx, wired, mask, out)
	out = heldInstall(ask, l, bs, unread, func(tool string) bool {
		return copies.startsFile(tool) && !inCI.startsNone(wired, copies, tool, tracked)
	}, out)
	for _, id := range slices.Sorted(maps.Keys(stood)) {
		out.Exempt, _ = cleared(out.Exempt, id, clears)
	}
	out = presetLines(out, ask.Tiers, sc.by.inCI, rulebook.words(), mask)
	if err := refused(); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	from := holdsFrom{book: rep.Book, units: units, judged: tool.Judged, contract: holds, unread: out.Unread, outside: outside, refused: ask.Readers.Refused, unopened: sc.by.shut, held: out.ProjectChecks, repo: repoFound, recorded: out.Recorded, partly: partly, date: date, mask: mask, others: others, own: out.Own, suppressed: out.Suppressed, counted: out.OwnCounted}
	out.Holds = holdsRecord(l, from)
	if err := listRules(ctx, p, l, ask, from, &out); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	ask.read.sayNoRecord(out.Holds, from)
	mustOnly(rep.Book, out.Findings)
	showRows(out.NotChecked, maskedShown(rep.names))
	out.Names = rep.names
	return out, got, halt
}
