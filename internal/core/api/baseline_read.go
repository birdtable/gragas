package coreapi

// The reading half of gragas baseline (baseline.go): a report through its
// tool's plugin, held against the record.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// readReport reads the report count names through its tool's plugin, and what
// it holds against the project's record.
func readReport(ctx context.Context, p port.Ports, la LedgerAsk, count model.CountReport, mask func(string) string) (_ reportRead, err error) {
	var none reportRead
	l, err := loadAtLock(ctx, p, la.Start, la.PinFile, la.Project)
	if hint, refused := copyHint(err); refused {
		return none, &ledgerStop{msg: Reason(err), wayOn: toType(hint), cause: err}
	}
	if err != nil {
		return none, err
	}
	_, got, err := projectBook(ctx, p, l, la.Project)
	if RefusedRelease(err) {
		return none, &ledgerStop{msg: saidSentence(Reason(err), mask), wayOn: advise(saidSentence(lockedHint(err, l), mask)), cause: err}
	}
	if err != nil {
		return none, err
	}
	if got == nil {
		return none, &ledgerStop{msg: "the pin reads a folder of rules and no release, so there is no rule a finding can be counted for",
			wayOn: advise("pin a release of a rulebook, then run it again")}
	}
	out := reportRead{root: l.Root, file: path.Join(l.Folder, la.Project.Files.Baselines)}
	if err := out.readRecord(p, la, mask); err != nil {
		return none, err
	}
	out.record = out.record.Renamed(project.CurrentIDs(got.book().Rules))
	out.have = out.record.Findings
	plugins := la.Project.Plugins
	chosen, err := chosenPlugins(ctx, plugins.Plugins, plugins.Root, got.book().Identity.Tested)
	if err != nil {
		return none, err
	}
	defer func() { err = errors.Join(err, closePresetPlugins(chosen)) }()
	pl, err := reportPlugin(ctx, plugins, chosen, count.Tool, mask)
	if err != nil {
		return none, err
	}
	m := pl.Manifest()
	out.tool, out.ref = m.Tool, model.PluginRef{Name: m.Name, Version: m.Version}
	if m.Wiring != nil {
		out.own = m.Wiring.Baseline
	}
	booked, err := bookedAt(ctx, p, l, la.Project, *got, projectBooked{pinned: l.Pin.Places, held: l.Records.Lock.Tools})
	if err != nil {
		return none, err
	}
	entries, _, err := completedWith(ctx, plugins.Plugins, plugins.Root, booked, m)
	if err != nil {
		return none, err
	}
	packages, err := buildPackages(booked.book, m.Tool, booked.units, entries)
	if err != nil {
		return none, err
	}
	if err := out.counts(ctx, p, pl, count, packages, mask); err != nil {
		return none, err
	}
	out.dropQuiet(booked, l.Folder)
	out.bugs = map[string]bool{}
	for _, rule := range booked.book.Rules {
		if project.OfBugs(rule) {
			out.bugs[string(rule.ID)] = true
		}
	}
	out.counted = project.CountReport(out.have, out.found, out.tool,
		project.Recording{First: !out.recorded(), NewRules: count.NewRules, Moved: count.Moved})
	return out, nil
}

// readRecord reads the record as the tree holds it; an absent one holds no
// findings.
func (r *reportRead) readRecord(p port.Ports, la LedgerAsk, mask func(string) string) error {
	data, err := p.Tree.Read(r.root, r.file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", r.file, err)
	}
	r.data, r.exists = data, true
	if r.record, err = parseRecord(p.Owned, la.Project.NamesFile, r.file, data); err != nil {
		return projectNotReady(err)
	}
	r.have = r.record.Findings
	return nil
}

// next is the record's bytes with the counts a yes would leave, the report's
// tool named, so that a later report of it is held to them.
func (r reportRead) next() ([]byte, error) {
	record := r.record
	record.Findings = r.counted.Next
	record.FindingTools = slices.Concat(record.FindingTools, []string{r.tool})
	return recordBytes(r.file, record)
}

// waysOut sets the record's exits to those its counts are to have, filled from
// asked, and refuses a rule newly counted that gets none.
func (r *reportRead) waysOut(asked model.CountReport, mask func(string) string) error {
	say := shownBy(mask)
	way := project.Exit{Tool: r.tool, Owner: asked.Owner, Ticket: asked.Ticket, ZeroBy: asked.ZeroBy}
	given := asked.Owner != "" || asked.Ticket != "" || asked.ZeroBy != ""
	if given {
		// a rule is named by each line and by none of the flags
		way.Rule = "any"
		if fault := project.ExitFault(way, r.record.Stages); fault != "" {
			return &ledgerStop{field: true, msg: "nothing is written: " + say(fault), wayOn: toType(wayOutCommand)}
		}
		way.Tool, way.Rule = "", ""
	} else {
		way = project.Exit{}
	}
	exits, lacking := project.CountedExits(r.record.Exits, r.have, r.counted.Next, r.tool, way)
	if len(lacking) > 0 {
		return &ledgerStop{field: true, msg: "nothing is written: " + count(len(lacking), "rule") + " newly counted with no owner, ticket and end: " + say(strings.Join(lacking[:min(len(lacking), 10)], ", ")),
			wayOn: toType(wayOutCommand)}
	}
	for _, e := range exits {
		if !slices.Contains(r.record.Exits, e) {
			r.given++
		}
	}
	r.record.Exits = exits
	return nil
}

// recorded says whether the record holds what a report of the tool found once.
func (r reportRead) recorded() bool { return slices.Contains(r.record.FindingTools, r.tool) }

// reportPlugin is the plugin that reads the report: the one of tool, or, with
// no tool named, the one alone that reads reports.
func reportPlugin(ctx context.Context, plugins AuditPlugins, chosen map[string]port.Plugin, tool string, mask func(string) string) (port.Plugin, error) {
	say := shownBy(mask)
	refOf := func(pl port.Plugin) string { m := pl.Manifest(); return shownParts("@", m.Name+"@"+m.Version, mask) }
	reads := func(pl port.Plugin) bool { return slices.Contains(pl.Manifest().Provides, plugin.OpReport) }
	if tool != "" {
		pl, found := chosen[tool]
		if !found {
			return nil, plugins.none(ctx, say(tool), unreadReport)
		}
		if !reads(pl) {
			return nil, &ledgerStop{msg: "the plugin " + refOf(pl) + " of " + say(tool) + " reads no report, so gragas cannot count one; nothing is written",
				wayOn: advise("use a release of the plugin that reads its tool's report")}
		}
		return pl, nil
	}
	var reading []port.Plugin
	var tools, others []string
	for _, name := range slices.Sorted(maps.Keys(chosen)) {
		if pl := chosen[name]; reads(pl) {
			reading, tools = append(reading, pl), append(tools, say(name))
		} else {
			others = append(others, refOf(pl))
		}
	}
	switch {
	case len(reading) == 1:
		return reading[0], nil
	case len(reading) > 1:
		return nil, &ledgerStop{field: true, msg: "the plugins of " + strings.Join(tools, ", ") + " all read reports: name the tool that wrote this one",
			wayOn: toType("gragas baseline <report> --tool <tool>")}
	case len(others) > 0:
		return nil, &ledgerStop{msg: "no plugin here reads a report (" + strings.Join(others, ", ") + "), so gragas cannot count one; nothing is written",
			wayOn: advise("use a release of the plugin that reads its tool's report")}
	}
	return nil, &ledgerStop{msg: "no plugin is installed, so no report can be read; nothing is written", wayOn: advise("install the plugin of the tool that wrote the report")}
}

// counts asks pl for the counts of the report, and holds each to the rules
// sent to it and to a row the record can hold.
func (r *reportRead) counts(ctx context.Context, p port.Ports, pl port.Plugin, count model.CountReport, packages []plugin.BuildPackage, mask func(string) string) error {
	say := shownBy(mask)
	refuse := func(format string, args ...any) error {
		return &ledgerStop{msg: fmt.Sprintf(format, args...), wayOn: advise("check the report's file and the plugin of its tool")}
	}
	// the report may lie in any folder, and a tree reads in none it has not opened
	var data []byte
	dir, err := p.Tree.Open(count.Dir)
	if err == nil {
		data, err = p.Tree.ReadWithin(dir, count.Name, maxReport, port.SoleName)
	}
	if err != nil {
		return refuse("the report %s cannot be read, or is past %d bytes: %s", say(count.Name), maxReport, say(Reason(err)))
	}
	m := pl.Manifest()
	vr, err := model.ParseRange(m.ToolVersions)
	if err != nil || vr.Lower.Version == "" {
		return refuse("the plugin of %s names no lowest version of its tool", say(m.Tool))
	}
	res, err := pl.Report(ctx, plugin.ReportRequest{ToolVersion: vr.Lower.Version, Root: string(r.root), Packages: packages,
		Report: plugin.File{Path: "report", Data: bytesOfFile(data)}})
	if err != nil {
		return refuse("the plugin of %s could not read the report: %s", say(m.Tool), say(Reason(err)))
	}
	sent := map[string]bool{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			for _, id := range e.Rules {
				sent[id] = true
			}
		}
	}
	sums := map[[2]string]int{}
	for _, c := range res.Counts {
		if !sent[c.Rule] {
			return refuse("the plugin of %s counts findings for %s, a rule it was not asked about", say(m.Tool), say(c.Rule))
		}
		sums[[2]string{c.Rule, c.Path}] += c.Count
	}
	for _, key := range slices.SortedFunc(maps.Keys(sums), func(a, b [2]string) int { return slices.Compare(a[:], b[:]) }) {
		r.found = append(r.found, model.BaselineRow{Count: sums[key], Path: key[1], Rule: key[0], Tool: m.Tool})
	}
	// what a plugin answers goes into the record as a read of it would take it
	if err := recordable(r.found); err != nil {
		return refuse("the plugin of %s gave a count the record cannot hold: %s", say(m.Tool), say(err.Error()))
	}
	r.unknown = res.Unknown
	return nil
}

// dropQuiet takes from found the rows of a rule at report where its file is,
// as one that waits or one the pin says so of: it fails nothing, so what is
// found of it is no old finding. folder is the project's, from the
// repository's root, as the paths of the rows are; a row outside it stays.
func (r *reportRead) dropQuiet(in projectBooked, folder string) {
	levels := project.WaitingLevels(in.levels, in.waits, in.day)
	rules := map[string]model.Rule{}
	for _, rule := range in.book.Rules {
		rules[string(rule.ID)] = rule
	}
	// at the root nothing is cut and every row is in the project
	below := ""
	if folder != "" && folder != "." {
		below = folder + "/"
	}
	r.found = slices.DeleteFunc(r.found, func(row model.BaselineRow) bool {
		at, inside := strings.CutPrefix(row.Path, below)
		if !inside {
			return false
		}
		k, ok := project.LevelAt(levels, rules[row.Rule], in.day, at)
		return ok && k.Is == model.LoudReport
	})
}
