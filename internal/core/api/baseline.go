package coreapi

// gragas baseline: the findings a project had when a person said yes, counted
// by tool, rule and file and kept in .gragas/baseline.jsonl (spec 16.7). The
// counts are of a report the project's own linter run wrote, read through the
// tool's plugin: gragas runs no linter, and writes no linter's own baseline
// file (S60). A count only goes down, unless a flag and a yes let it up.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

const (
	// maxReport is the most of a linter's report gragas reads, so that it and
	// the rules sent with it fit in one request.
	maxReport = 16 << 20
	// maxShownRows is how many rows one section of a plan shows.
	maxShownRows = 500
	// maxShownUnknown is how many names of a tool's own rules are shown.
	maxShownUnknown = 50
	// unreadReport is what cannot be done without a plugin that reads reports.
	unreadReport = "its report cannot be read"
)

// reportRead is one reading of a report against the record.
type reportRead struct {
	ledgerFile
	ref     model.PluginRef
	tool    string
	have    []model.BaselineRow
	counted project.Counted
	found   []model.BaselineRow
	bugs    map[string]bool
	// record is the whole file, its lines of the other kinds too
	record  project.WeakerRecord
	unknown []string
	own     *plugin.WiringBaseline
	// after is the record a yes would leave.
	after []byte
}

// Baseline is the change that records the counts of the report count names in
// the project la names, or makes the record smaller. A report that holds more
// than the record is refused, unless count lets it in.
func Baseline(ctx context.Context, p port.Ports, ask model.ChangeAsk, la LedgerAsk, count model.CountReport) (*Change, *model.Refusal, error) {
	mask, err := planWords(p.Owned, la.Project.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	read := func(ctx context.Context) (reportRead, error) {
		if _, err := recorded(ask.Who); err != nil {
			return reportRead{}, err
		}
		r, err := readReport(ctx, p, la, count, mask)
		if err != nil {
			return r, err
		}
		if len(r.counted.Grown) > 0 {
			return r, grownRefused(r, mask)
		}
		// recordable weighed the report's counts alone, not the record whole
		if r.after, err = r.next(); err != nil {
			return r, &ledgerStop{msg: "nothing is written: " + shownBy(mask)(err.Error()),
				wayOn: advise("make the record smaller: take out lines it no longer needs"), cause: err}
		}
		return r, nil
	}
	first, err := read(ctx)
	if r, refused, err := ledgerRefusal(err); refused || err != nil {
		return nil, r, err
	}
	var cur reportRead
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.file},
		Plan: func(ctx context.Context) (model.Plan, error) {
			r, err := read(ctx)
			if err != nil {
				return model.Plan{}, err
			}
			cur = r
			return planBaseline(r, ask.Command, mask), nil
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			if len(d.Changes) == 0 {
				return nil, nil
			}
			t := model.Target{Path: cur.file, Data: cur.after}
			if cur.exists {
				t.Before = apply.DigestBytes(cur.data)
			}
			return []model.Target{t}, nil
		},
	}
	ch := NewChange(p, first.root, spec)
	ch.closing = func() (string, string) {
		return "recorded " + totalOf(cur.found) + " in " + saidBy("/", cur.file, mask), ""
	}
	return ch, nil, nil
}

// CheckBaseline is what the report count names holds against the record, with
// nothing written: the plan that says it, and whether it holds more findings
// than recorded.
func CheckBaseline(ctx context.Context, p port.Ports, command string, la LedgerAsk, count model.CountReport) (model.Plan, bool, *model.Refusal, error) {
	mask, err := planWords(p.Owned, la.Project.NamesFile)
	if err != nil {
		return model.Plan{}, false, nil, err
	}
	r, err := readReport(ctx, p, la, count, mask)
	if refusal, refused, err := ledgerRefusal(err); refused || err != nil {
		return model.Plan{}, false, refusal, err
	}
	// a tool never recorded is not one recorded with no findings, which a
	// pass would leave unsaid
	if !r.recorded() {
		refusal, _, err := ledgerRefusal(&ledgerStop{msg: "the record holds no findings of " + shownBy(mask)(r.tool) + " yet, so there is nothing to hold the report against",
			wayOn: toType("gragas baseline <report> --apply")})
		return model.Plan{}, false, refusal, err
	}
	// with no flag, and as though there were a record, so nothing is let in
	got := project.CountReport(r.have, r.found, r.tool, project.Recording{})
	out := model.Plan{Command: command, Inputs: []model.Input{r.input()}}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section { return checkedSections(r, got, say) })
	return out, len(got.Grown) > 0, nil, nil
}

// shownBy is say with what a screen cannot show escaped: a report's names are
// not trusted.
func shownBy(say func(string) string) func(string) string {
	return func(s string) string { return plugin.Shown(say(s)) }
}

// shownParts is text as say lets its parts be said, then escaped once: an
// escape said again would be another one.
func shownParts(sep, text string, say func(string) string) string {
	return plugin.Shown(saidBy(sep, text, say))
}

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
	plugins := la.Project.Plugins
	chosen, err := chosenPlugins(ctx, plugins.Plugins, plugins.Root, got.book.Identity.Tested)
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
	data, err := p.Tree.ReadWithin(model.Root(count.Dir), count.Name, maxReport, port.SoleName)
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

// totalOf is how many findings, of how many rules and files, rows hold.
func totalOf(rows []model.BaselineRow) string {
	n, rules, files := 0, map[string]bool{}, map[string]bool{}
	for _, row := range rows {
		n += row.Count
		rules[row.Rule], files[row.Path] = true, true
	}
	return count(n, "finding") + " of " + count(len(rules), "rule") + " in " + count(len(files), "file")
}

// count is n of noun.
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// grownRefused is the refusal of a report that holds more than the record lets
// in.
func grownRefused(r reportRead, mask func(string) string) error {
	lines := grownLines(r.counted.Grown, mask)
	if len(lines) > 10 {
		lines = append(lines[:10], "and "+strconv.Itoa(len(lines)-10)+" more")
	}
	return &ledgerStop{msg: "the report holds more findings than recorded, so nothing is written: " + strings.Join(lines, "; "),
		wayOn: advise("fix them; --new-rules takes in the findings of rules counted for the first time, and --moved those of a moved file")}
}

func grownLines(grown []project.Growth, mask func(string) string) []string {
	say := shownBy(mask)
	out := make([]string, len(grown))
	for i, g := range grown {
		out[i] = say(g.Rule) + " in " + shownParts("/", g.Path, mask) + ": " + strconv.Itoa(g.Was) + " recorded, " + strconv.Itoa(g.Now) + " now"
	}
	return out
}

// planBaseline is the plan of r for command: nothing to do when the record
// would hold what it holds. The delta names rules and totals, never a file of
// the project: it is what the journal keeps (S13).
func planBaseline(r reportRead, command string, mask func(string) string) model.Plan {
	out := model.Plan{Command: command, Inputs: []model.Input{r.input()}}
	if r.exists && string(r.after) == string(r.data) || !r.exists && len(r.after) == 0 {
		return out
	}
	was, now := byRule(r.have, r.tool), byRule(r.counted.Next, r.tool)
	rules := maps.Clone(was)
	maps.Copy(rules, now)
	var changes []model.Change
	for _, rule := range slices.Sorted(maps.Keys(rules)) {
		if was[rule] != now[rule] {
			changes = append(changes, model.Change{Entity: "baseline:" + r.tool + ":" + rule, Field: "count", Before: strconv.Itoa(was[rule]), After: strconv.Itoa(now[rule])})
		}
	}
	// a moved file changes rows and no total
	record := model.Change{Entity: "baseline:" + r.tool, Field: "record", After: string(apply.DigestBytes(r.after))}
	if r.exists {
		record.Before = string(apply.DigestBytes(r.data))
	}
	out.Delta = model.Delta{Changes: append(changes, record)}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section { return baselineSections(r, say) })
	return out
}

// byRule is the findings of tool rows hold, by rule.
func byRule(rows []model.BaselineRow, tool string) map[string]int {
	out := map[string]int{}
	for _, row := range rows {
		if row.Tool == tool {
			out[row.Rule] += row.Count
		}
	}
	return out
}

// rowLines are the first rows, a line for a rule and a file.
func rowLines(rows []model.BaselineRow, mask func(string) string) []string {
	say := shownBy(mask)
	var out []string
	for i, row := range rows {
		if i == maxShownRows {
			return append(out, "and "+strconv.Itoa(len(rows)-i)+" more lines")
		}
		out = append(out, say(row.Rule)+"  "+shownParts("/", row.Path, mask)+"  "+strconv.Itoa(row.Count))
	}
	return out
}

// baselineSections are the sections of r's plan as say lets their words be
// said: the findings of rules of the subject bugs first and apart.
func baselineSections(r reportRead, mask func(string) string) []model.Section {
	say := shownBy(mask)
	var bugs, others []model.BaselineRow
	for _, row := range r.found {
		if r.bugs[row.Rule] {
			bugs = append(bugs, row)
		} else {
			others = append(others, row)
		}
	}
	var out []model.Section
	if len(bugs) > 0 {
		out = append(out, model.Section{Title: "bugs, to fix before they are recorded: " + totalOf(bugs), Lines: rowLines(bugs, mask)})
	}
	if len(others) > 0 {
		out = append(out, model.Section{Title: "the other findings: " + totalOf(others), Lines: rowLines(others, mask)})
	}
	record := []string{"the report of " + say(r.tool) + " holds " + totalOf(r.found)}
	if r.counted.Fewer > 0 {
		// a finding that moved is counted here and among the added, so no word on the record's size
		record = append(record, "no longer in the file recorded: "+count(r.counted.Fewer, "finding")+", taken out of the record")
	}
	out = append(out, model.Section{Title: "the record", Lines: record})
	if r.recorded() && len(r.counted.Added) > 0 {
		extra := map[string]int{}
		for _, g := range r.counted.Added {
			extra[g.Rule] += g.Now - g.Was
		}
		var lines []string
		for _, rule := range slices.Sorted(maps.Keys(extra)) {
			lines = append(lines, say(rule)+": "+count(extra[rule], "finding")+" added")
		}
		out = append(out, model.Section{Title: "added to the record: " + count(len(extra), "rule"), Lines: lines})
	}
	if len(r.unknown) > 0 {
		var lines []string
		for i, name := range r.unknown {
			if i == maxShownUnknown {
				lines = append(lines, "and "+strconv.Itoa(len(r.unknown)-i)+" more")
				break
			}
			lines = append(lines, say(name))
		}
		out = append(out, model.Section{Title: "not counted, no rule states them", Lines: lines})
	}
	if own := ownBaselineLines(r, say); len(own) > 0 {
		out = append(out, model.Section{Title: say(r.tool) + "'s own way to report only what is new (gragas writes none of it)", Lines: own})
	}
	return out
}

// ownBaselineLines is how the tool starts on old code, from its plugin's
// manifest: a command a person runs, or a setting they write.
func ownBaselineLines(r reportRead, say func(string) string) []string {
	switch {
	case r.own == nil:
		return nil
	case r.own.Command != nil:
		return []string{"run: " + say(*r.own.Command)}
	case r.own.Setting != nil:
		return []string{"set " + say(r.own.Setting.At) + " to " + say(r.own.Setting.Value) + " in its settings"}
	}
	return nil
}

// checkedSections are what a check of a report says.
func checkedSections(r reportRead, got project.Counted, mask func(string) string) []model.Section {
	say := shownBy(mask)
	switch {
	case len(got.Grown) > 0:
		lines := grownLines(got.Grown, mask)
		if len(lines) > maxShownRows {
			lines = append(lines[:maxShownRows], "and "+strconv.Itoa(len(lines)-maxShownRows)+" more")
		}
		return []model.Section{{Title: "more findings than recorded", Lines: lines}}
	case got.Fewer > 0:
		return []model.Section{{Title: "no more findings than recorded", Lines: []string{
			count(got.Fewer, "finding") + " fewer than recorded: gragas baseline <report> --apply makes the record smaller"}}}
	}
	return []model.Section{{Title: "no more findings than recorded", Lines: []string{"the report of " + say(r.tool) + " holds what is recorded or less"}}}
}
