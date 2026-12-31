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

// judgeProject is checkProject's answer, before the look at the folder.
func judgeProject(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.ProjectCheck, *pinnedRelease, error) {
	rep, got, err := projectBook(ctx, p, l, ask)
	if err != nil {
		return model.ProjectCheck{}, nil, err
	}
	// a release with no bundle holds no content to read its files by: what is
	// read of it from here on is read as it was walked
	p, refused := heldUncontained(p, l, got)
	ask.Plugins = ask.Plugins.following(atRelease(p.Tree, l.Rulebook, got))
	engineRow, ships, err := mayRun(ctx, p, l, ask, rep.Book, got)
	if err != nil {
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
	l = l.WithPackages(nested.Pins)
	l.Pin.Skips = project.LineSkips(project.TakeOf(l.Pin, rep.Book.Rules), l.Pin.Skips, rep.Book.Rules)
	// the merge base is compared with the scopes as the files declare them;
	// everything else judges under the pin's take
	declared := units
	units = underTake(units, l, rep.Book.Rules)
	sc := scopeBook(rep.Book, units)
	sc.read = ask.read
	bs := sc.all
	out := model.ProjectCheck{Findings: []model.GateFinding{}, Exempt: append([]string{}, sc.exempt...), NotChecked: []model.NotChecked{}}
	out = eachPublisherChecks(ctx, p, atPin{l, got}, ask, loginsThen(rep.names.Mask), out)
	out.NotChecked = append(out.NotChecked, unitRows(sc, units, l.PinPath, walked)...)
	out.NotChecked = append(out.NotChecked, baseLeftOutRows(rep.Book, l)...)
	now := scopeNow{l, project.DeclaredScope(rep.Book, l.Pin.Tags), declared, nested, rep.Book.Rules, project.ImplicationsOf(rep.Book.Vocabulary), date, maskedShown(rep.names)}
	out.NotChecked = append(out.NotChecked, narrowedRows(now.declared, units, loginsThen(rep.names.Mask))...)
	out.Findings = append(out.Findings, noKindFindings(sc, units, l.PinPath)...)
	out.NotChecked, out.Nested = append(out.NotChecked, nestedRows(nested, loginsThen(rep.names.Mask))...), nested.Projects
	out.Findings = append(out.Findings, brokenPackages(nested, projectPinPath, loginsThen(rep.names.Mask))...)
	out.NotChecked = append(out.NotChecked, linkedFolderRows(ctx, p.Tree, repo, l, ask.OpenHistory)...)
	if out, err = oldManifestChecks(ctx, p, repo, l, ask, out); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	if engineRow != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: engineRow})
	}
	out.NotChecked = append(out.NotChecked, uncomposedBase(rep.Book.Identity, loginsThen(rep.names.Mask))...)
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
	out = fromTheRoot(out, l, rep.Book.Rules, followed, ask.Readers.Folders)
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
		sc.by = pluginTools{book: rep.Book, bundles: p.Bundles, exempt: liveRowsAt(repo, date), show: show, pinned: l.Pin.Places, judged: followed,
			modules: moduleImports(p.Dependencies, p.Tree, l.Root, l.Folder), placed: placedByTool(l),
			pinOut: pinLeftOut(rep.Book, l.Folder, project.TakeOf(l.Pin, rep.Book.Rules), l.Pin.Skips, date)}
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
			ExemptAt:     liveRowsNamed(repo, date),
			ExemptFolder: liveRowsOfFolder(repo, date), Entries: reading.entries(rep.Book.Identity.Tested, configs), TOML: audit.TOML(ask.TOML),
			Kinds: unitKinds(units), KindsAt: unitKindsAt(units), UnitOf: unitVerdicts(rep.Book, units),
			Weigh: weigh(rep.Book, show, followed), Against: judge, Shown: show, Tracked: tracked(), Owners: owned,
			Skipped: func(rule string) bool {
				_, ok := orSkipped(noRow, l.Pin.Skips, date)(rule)
				return ok
			},
		}, units, asked)
		halt = errors.Join(tool.Halt, done())
		out.NotChecked = append(out.NotChecked, unfollowedTags(l, rep.Book, p.Dependencies, tracked(), show, ask.Line)...)
		showFiles(&tool, show)
		read = slices.Concat(configs, said)
		rows = append(rows, unjudgedTools(notByContract(bs), read, noReader(ask))...)
		out.NotChecked = append(out.NotChecked, leftTools(rep.Book, bs, read, locked, sc.by.bound, rows)...)
	}
	out.NotChecked = append(out.NotChecked, toolRuleRows(rep.Book, units, sc.by, bs, l.Pin.Parts())...)
	// a rule a skip leaves out of the whole project is judged by nothing; skipChecks lists the skip
	skipped := orSkipped(noRow, l.Pin.Skips, date)
	toolFound := func(f audit.Finding) model.GateFinding {
		cf := ConfigFinding(f)
		return ruleFinding(f.Rule, gateFinding(model.GateToolConfig, cf.where(), cf.File, cf.Line, f.Rule+" ("+strings.TrimSpace(f.Tool+" "+f.Key)+"): "+f.Missing, toolFix(toolKind(configs, f.Tool), f)))
	}
	out.Findings = append(out.Findings, unskipped(tool.Findings, skipped, toolFound)...)
	notJudged(&out, tool)
	clears := wholeClears(repo, date)
	mustOf := func(tool string) []model.RuleID {
		return mustHeldBy(rep.Book, bs, []string{tool}, orSkipped(rowOf(clears), l.Pin.Skips, date))
	}
	out.Exempt = append(out.Exempt, configExemptRows(tool.Exempt)...)
	out.NotChecked = append(out.NotChecked, leftTools(rep.Book, bs, read, locked, sc.by.bound, auditRows(bs, tool.NotChecked, mustOf))...)
	out.NotChecked = append(askedNowhere(out.NotChecked, gone), sc.by.leftUnnamed(unopened, gone)...)

	words := ask.Readers.Words.read
	out.NotChecked = append(out.NotChecked, wordsRows(words)...)
	judged := tierInput{repo: repo, ask: ask, words: words, sources: sources, date: date, names: rep.names, atBase: workflowsAtBase(ctx, l, ask), tracked: tracked}.judge()
	out.NotChecked = append(out.NotChecked, judged.rows...)
	halt = errors.Join(halt, judged.result.Halt)
	out, holds := judged.addTo(out, repo, ask, bs, l.Pin.Parts())
	out = hooksLook{l, ask, repo, tracked, date}.addTo(ctx, out)
	out.Findings = append(out.Findings, exemptionFindings(repo, rep.Book, date, memberSay(rep.names))...)
	out.Findings = append(out.Findings, oldShared(repo)...)
	out = listReplaced(skipChecks(l, rep.Book.Rules, date, out), rep.replaced, rep.Book.Rules)
	out = levelChecks(l, rep.Book.Rules, date, out)
	proven := claimsProven(ctx, p, l, rep.Book, ask, loginsThen(rep.names.Mask))
	out = requiredChecks(l, rep.Book, date, out)
	out.Exempt = append(out.Exempt, conflictRows(rep.settledBooks, rep.staleLines, func(s string) string { return textSaid(rep.names, s) })...)
	if out, err = changeChecks(withoutStale(l, rep.staleLines), rep.Book, date, claimsSaid{func(s string) string { return textSaid(rep.names, s) }, proven}, out); err != nil {
		return out, got, projectNotReady(err)
	}
	if out, err = wordsChecks(p, l, rep.Book.Rules, func(s string) string { return textSaid(rep.names, s) }, out); err != nil {
		return out, got, projectNotReady(err)
	}
	if out, err = ownExampleChecks(ctx, ownOf{p, l, ask.OpenHistory}, rep.Book, date, func(s string) string { return textSaid(rep.names, s) }, out); err != nil {
		return out, got, projectNotReady(err)
	}
	// the rows of the rules that wait are said here, once the placed files have
	// been held: of several rulebooks what waits is worked out there
	waitsAt := len(out.Exempt)
	waits := waitsOf(l)
	seat := sc.by.heldSeat(l, rep.Book, units, ask, ask.Tiers.holdsIn(repo), configs...)
	unlaid := l // as the base would seat it, with no layout of the project's own
	unlaid.Records.Layout = nil
	out = placesRefused(rep.Book, l, rep.listed(), out)
	out = baseChecks(ctx, l, baseRules{rep.Book, seat, sc.by.heldSeat(unlaid, rep.Book, units, ask, ask.Tiers.holdsIn(repo), configs...), rep.listed(), rep.names}, ask, out)
	out = scopeBaseChecks(ctx, p, now, ask, rep.listed(), out)
	rulebook := atRelease(p.Tree, l.Rulebook, got)
	byDigest := len(out.Findings)
	copies := readInstalled(ctx, rulebook, l, ask, rep.Book.Identity.Tested, got)
	installed, rows, unread, lost := installedChecks(l, units, copies)
	installed = append(installed, copies.notHeldRuns(toolsInPlay(askedOf(bs, gone)))...)
	// a skip of the whole project is said by skipChecks, a row by cleared
	var unreadExempt, lostExempt []string
	out.Unread = slices.DeleteFunc(mustHeldBy(rep.Book, bs, unread, skipped), func(id model.RuleID) (ok bool) {
		unreadExempt, ok = cleared(unreadExempt, id, clears)
		return ok
	})
	out.NotChecked = append(out.NotChecked, unbuiltRows(rep.Book, bs, unread, out.Unread, copies.lock.ReleaseVersion())...)
	var unjudged []unjudgedRule
	if lost != "" {
		unjudged, lostExempt = unheldRules(rep.Book, bs, lost, skipped, clears)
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
	out, unheld := placedChecks(ctx, p, repo, placedCheck{said: &waits, modules: moduleImports(p.Dependencies, p.Tree, l.Root, l.Folder), judged: onDisk, bare: bare, stricter: stricter, recorded: recorded, boundKeys: keysBound(bs), judgedEntries: tool.Judged, l: l, ask: ask, out: out, read: got, names: rep.names, sources: configs, units: units, declared: declared, hooks: &hooks, rulesOf: rulesOf, tracked: tracked, off: off})
	out.Exempt = slices.Insert(out.Exempt, waitsAt, waitsSaid(waits, date)...)
	halt = errors.Join(halt, maskedRefusal(p.Owned, ask.NamesFile, unheld))
	out = agentChecks(ctx, p, l, ask, rep, out)
	ruleByDigest(out.Findings[byDigest:], repoRules(rep.Book, l.Pin.Parts()))
	out.Findings = ownDifferences(out.Findings, &tool, stricter, toolFound)
	listRecorded(out.Findings, tool.Findings, recorded, toolFound)
	out.Findings = goneSaidOnce(out.Findings, tool.Findings, toolFound)
	pkg, stopped := packageChecks(ctx, p.Tree, l, ask.Files.Lock, rep.names)
	out.Findings, halt = append(out.Findings, pkg...), errors.Join(halt, stopped)
	out.NotChecked = append(out.NotChecked, namesRows(ask.NamesFile, rep.Notices)...)
	ignoring := suppressions{ask.Readers.Rows, rep.Book.Rules, bs, l.Pin.Skips, l.Folder, date, loginsThen(rep.names.Mask), unitVerdicts(rep.Book, units), commentRecordOf(ctx, p.Tree, l, ask)}
	var ignored *ignoreLines
	if ignoring.judges() {
		ignored = &ignoreLines{clears: ignoring.clears, binds: ignoring.binds}
	}
	repoFound := repoChecks(ctx, p, l, rep, repo, repoAsk{ask, rulebook, judged.tasksRead, judged.race, nested.Projects, ignored, bare, orSkipped(rowOf(clears), l.Pin.Skips, date)})
	out = repoFound.AddTo(out)
	out = suppressionChecks(ignoring, ignored, out)
	out = skipPathChecks(repo, l, rep.Book.Rules, excused{date, ignoring.fingerprinted(ignored), now.show}, heldBefore(ctx, l, ask, maskedShown(rep.names)), out)
	if err := errors.Join(addRenderings(ctx, p, l, ask, rep.names, &out), addCitations(ctx, p, l, ask, rep, &out)); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	tools := found.states(rep.Book.Identity.Tested)
	out, taken := stateChecks(ctx, p, l, stateRun{date, tools, rep.names}, ask, out)
	books := entryBooks(rep.Book, got)
	out = releaseChecks(l, books, ask.Files.Lock, tools, taken, out)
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
	out, partly := recordedChecks(ctx, p, l, ask, recordedBook{rep.Book, seat, rep.names, systems}, out)
	waivedRun := func(rule string) (string, bool) { return checksWaiver(l, ask, rule) }
	reached := (&recordedCheck{ask: ask}).reached
	elsewhere := judgedElsewhere(holdsFrom{book: rep.Book, judged: tool.Judged, contract: holds, unread: out.Unread, held: out.ProjectChecks, repo: repoFound})
	unrecorded, exempt := unrecordedRules(recordedRules(rep.Book, seat), out, elsewhere, checksFile(l, ask), reached, waivedRun)
	looked := waitingLook{known: tracked().Known, look: sync.OnceValue(func() markLook {
		return lookAt(p.Dependencies, l.Root, nested, aboutFiles(tracked().Paths, l.Folder, copies.lock, configs), aboutFiles(tracked().Paths, l.Folder, nil, nil))
	})}
	unplaced, placeExempt, standing := unplacedRules(rep.Book, bs, sc.by, out, heldOff{elsewhere, skipped, clears}, looked)
	out.NotChecked = append(out.NotChecked, standing...)
	out.NotChecked = append(out.NotChecked, emptyPlaces(rep.Book, l.Pin.Places, mustHeldBy(rep.Book, bs, toolsInPlay(bs), skipped), l.Folder, looked)...)
	out.Exempt = append(out.Exempt, slices.Concat(exempt, placeExempt)...)
	mask := loginsThen(rep.names.Mask)
	out = baseFound(ctx, l, ask, mask, out)
	out = wiringChecks(ctx, wiredProject{l, ask, repo}, hooks, mask, out)
	out = ciApprovalChecks(repo, l, ships, ask.Tiers, mask, out)
	stood := map[model.RuleID]string{}
	inCI, wired := ciTools{rep.Book, askedOf(bs, gone), sc.by.inCI, stood, rowOf(clears), l.Pin.Skips, date, rulebook.words(), copies.notHeldRuns, gone, rulebook.manifestsOf, onDisk, off}, wiredProject{l, ask, repo}
	out, unrun := inCI.check(ctx, wired, mask, out)
	out = heldInstall(ask, l, bs, unread, func(tool string) bool {
		return copies.startsFile(tool) && !inCI.startsNone(wired, copies, tool, tracked)
	}, out)
	for _, id := range slices.Sorted(maps.Keys(stood)) {
		out.Exempt, _ = cleared(out.Exempt, id, clears)
	}
	rules := slices.Concat(unjudged, unrecorded, unplaced, unrun)
	out = notJudgedByAny(out, rules)
	out = presetLines(out, ask.Tiers, sc.by.inCI, rulebook.words(), mask)
	if err := refused(); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	from := holdsFrom{book: rep.Book, claimProofs: proven, units: units, judged: tool.Judged, contract: holds, unread: out.Unread, outside: outside, refused: ask.Readers.Refused, unopened: sc.by.shut, held: out.ProjectChecks, repo: repoFound, recorded: out.Recorded, partly: partly, date: date, mask: mask, own: out.Own, suppressed: out.Suppressed, counted: out.OwnCounted, noPlugin: noPluginOf(locked, sc.by.installed)}
	from.replaced = rep.replaced
	from.proven = provenBy(p, l, got, rep, ask.Releases.Contracts)
	out.Holds = holdsRecord(l, from)
	if err := listRules(ctx, p, l, ask, from, &out); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	ask.read.sayNoRecord(out.Holds, from)
	out.Unread = notListed(out.Unread, rules)
	mustOnly(rep.Book, out.Findings)
	sayUnadded(p.Tree, l, ask.start, tracked(), rep.names, out.NotChecked)
	showRows(out.NotChecked, maskedShown(rep.names))
	out.Names = rep.names
	return out, got, halt
}

// waitsOf are the rules l's lock says wait.
func waitsOf(l project.Loaded) []model.LockWait {
	if l.Records.Lock == nil {
		return nil
	}
	return l.Records.Lock.Waits
}

// entryBooks are the books of got's entries, or book alone where it has none.
func entryBooks(book model.Book, got *pinnedRelease) []model.Book {
	if got == nil || got.entries == nil {
		return []model.Book{book}
	}
	var books []model.Book
	for _, e := range got.entries {
		books = append(books, e.book)
	}
	return books
}

func configExemptRows(exempt []audit.Exempt) []string {
	rows := make([]string, 0, len(exempt))
	for _, e := range exempt {
		rows = append(rows, ConfigExempt{ConfigFinding(e.Finding), e.Until}.String())
	}
	return rows
}

// underTake is units with each scope under the pin's take, so that a rule it does
// not take is asked of no config. The lines of skip stay out: each check asks
// them itself.
func underTake(units []unit, l project.Loaded, rules []model.Rule) []unit {
	return underLines(units, l.Folder, project.TakeOf(l.Pin, rules))
}

// underLines is units with each scope under the lines of take of the project in
// folder.
func underLines(units []unit, folder string, take []model.Take) []unit {
	out := slices.Clone(units)
	for i := range out {
		out[i].scope = out[i].scope.Under(folder, take, nil, "")
	}
	return out
}

// unskipped is each of found, what the tools' configs miss, that no skip takes,
// as said says it.
func unskipped(found []audit.Finding, skipped func(string) (string, bool), said func(audit.Finding) model.GateFinding) []model.GateFinding {
	var out []model.GateFinding
	for _, f := range found {
		if _, ok := skipped(f.Rule); !ok {
			out = append(out, said(f))
		}
	}
	return out
}
