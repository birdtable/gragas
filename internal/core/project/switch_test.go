package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func switchRules(ids ...string) []model.Rule {
	var out []model.Rule
	for _, id := range ids {
		out = append(out, model.Rule{ID: model.RuleID(id)})
	}
	return out
}

func switchRow(left, arrived string, mark model.MapMark) model.RuleMapRow {
	return model.RuleMapRow{Left: model.RuleID(left), Arrived: model.RuleID(arrived), Mark: mark}
}

// switchFrom is acme 1.2.0, whose rules a.1 to a.4 the plants map toward
// globex 2.0.0's g.1 to g.4.
func switchInput() project.SwitchInput {
	return project.SwitchInput{
		From: project.SwitchSide{Rulebook: "acme", Version: "1.2.0", Rules: switchRules("a.1", "a.2", "a.3", "a.4")},
		To:   project.SwitchSide{Rulebook: "globex", Version: "2.0.0", Rules: switchRules("g.1", "g.2", "g.3", "g.9")},
	}
}

// acmeMap is the map acme publishes toward globex: a.1 is kept, a.2 is
// tighter, a.3 weaker and a.4 gone.
func acmeMap() model.BundleRuleMap {
	return model.BundleRuleMap{Toward: "globex", Rows: []model.RuleMapRow{
		switchRow("a.1", "g.1", model.MapSame), switchRow("a.2", "g.2", model.MapTighter),
		switchRow("a.3", "g.3", model.MapWeaker), switchRow("a.4", "", model.MapNone),
	}}
}

func sectionOf(t *testing.T, sections []model.Section, title string) []string {
	t.Helper()
	for _, s := range sections {
		if s.Title == title {
			return s.Lines
		}
	}
	return nil
}

func hasLine(lines []string, parts ...string) bool {
	return slices.ContainsFunc(lines, func(l string) bool {
		for _, p := range parts {
			if !strings.Contains(l, p) {
				return false
			}
		}
		return true
	})
}

// TestASwitchReadsTheMapInItsDirection: the map the rulebook left publishes
// toward the one arrived at is read as written, and wins over the arrived
// one's, used whole and never merged; with only the arrived one's, its rows
// are read in reverse, tighter and weaker swapped; the plan names the map
// and the side that published it. A rule of the target nothing arrives at is
// new. Risk: a reversed map read forwards, calling a weaker rule tighter, or
// two maps merged into one no side published.
func TestASwitchReadsTheMapInItsDirection(t *testing.T) {
	t.Parallel()
	globexMap := model.BundleRuleMap{Toward: "acme", Rows: []model.RuleMapRow{
		switchRow("g.1", "a.1", model.MapSame), switchRow("g.2", "a.2", model.MapWeaker),
		switchRow("g.3", "a.3", model.MapTighter), switchRow("g.9", "", model.MapNone),
	}}
	other := model.BundleRuleMap{Toward: "initech", Rows: []model.RuleMapRow{switchRow("a.4", "i.4", model.MapSame)}}
	for _, tc := range []struct {
		name         string
		fromMaps     []model.BundleRuleMap
		toMaps       []model.BundleRuleMap
		source       []string
		rules, never [][]string
	}{
		{
			name: "the map left", fromMaps: []model.BundleRuleMap{other, acmeMap()},
			source: []string{"the rule map acme publishes toward globex", "release 1.2.0", "used whole"},
			rules:  [][]string{{"kept: a.1 is g.1"}, {"tighter: a.2 becomes g.2"}, {"weaker: a.3 becomes g.3"}, {"gone: a.4"}, {"new: g.9"}},
			never:  [][]string{{"guess"}, {"i.4"}},
		},
		{
			name: "the map arrived at, reversed", toMaps: []model.BundleRuleMap{globexMap},
			source: []string{"the rule map globex publishes toward acme", "release 2.0.0", "read in reverse"},
			rules:  [][]string{{"kept: a.1 is g.1"}, {"tighter: a.2 becomes g.2"}, {"weaker: a.3 becomes g.3"}, {"gone: a.4"}, {"new: g.9"}},
			never:  [][]string{{"guess"}, {"weaker: a.2"}, {"tighter: a.3"}},
		},
		{
			name: "both, the map left used whole", fromMaps: []model.BundleRuleMap{{Toward: "globex", Rows: []model.RuleMapRow{switchRow("a.1", "g.1", model.MapSame)}}},
			toMaps: []model.BundleRuleMap{globexMap},
			source: []string{"the rule map acme publishes toward globex"},
			rules:  [][]string{{"kept: a.1 is g.1"}, {"gone: a.2"}, {"gone: a.3"}, {"new: g.2"}, {"new: g.3"}},
			never:  [][]string{{"globex publishes"}, {"tighter"}, {"weaker"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := switchInput()
			in.From.Maps, in.To.Maps = tc.fromMaps, tc.toMaps
			_, sections := project.PlanSwitch(in)
			if src := sectionOf(t, sections, project.SwitchMap); !hasLine(src, tc.source...) {
				t.Errorf("the map section %q does not say %q", src, tc.source)
			}
			lines := sectionOf(t, sections, project.SwitchRules)
			for _, want := range tc.rules {
				if !hasLine(lines, want...) {
					t.Errorf("the rules %q lack a line saying %q", lines, want)
				}
			}
			for _, never := range tc.never {
				if hasLine(lines, never...) {
					t.Errorf("the rules %q have a line saying %q", lines, never)
				}
			}
		})
	}
}

// TestASwitchSaysWhatAPublishedMapLeavesUnclear: a map comes from a release
// others wrote. A mark that is none of the four is said to be unknown, with no
// word of it repeated and nothing said of the bindings, and the rule still moves
// to the one the row names. A row marked none that names a rule all the same
// leads nowhere, and the rule it names is new. Risk: a plan that gives a reason
// that is not so, or a rule of the target that no line of the plan names.
func TestASwitchSaysWhatAPublishedMapLeavesUnclear(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Maps = []model.BundleRuleMap{{Toward: "globex", Rows: []model.RuleMapRow{
		switchRow("a.1", "g.1", "kept"), switchRow("a.2", "g.2", model.MapNone), switchRow("a.3", "g.3", model.MapSame)}}}
	in.Skips = []model.Skip{{Rule: "a.1", In: []string{"cmd"}}, {Rule: "a.2", In: []string{"cmd"}}}
	_, sections := project.PlanSwitch(in)
	lines := sectionOf(t, sections, project.SwitchRules)
	for _, want := range []string{"not compared: a.1 becomes g.1, and the rule map's mark for it is none that this gragas knows",
		"gone: a.2, which nothing in globex 2.0.0 arrives at", "kept: a.3 is g.3", "new: g.2, which nothing in acme 1.2.0 arrives at"} {
		if !slices.Contains(lines, want) {
			t.Errorf("the rules %q lack %q", lines, want)
		}
	}
	if hasLine(lines, "bindings") || hasLine(lines, `"kept"`) {
		t.Errorf("the rules %q speak of the bindings or repeat the mark", lines)
	}
	moved := sectionOf(t, sections, project.SwitchRekeyed)
	if !hasLine(moved, "skip of a.1", "re-keyed to g.1") || !hasLine(moved, "skip of a.2", "orphaned") {
		t.Errorf("the records %q do not say where each skip goes", moved)
	}
}

// TestASwitchLetsARowMarkedNoneLeadNoRecord: a published map may name one rule
// of the rulebook left twice, first in a row marked none that names a rule all
// the same, then in a row with another mark. The second row says what the rule
// becomes: its skip and its baseline move there, and the rule the first row
// names is new. It is so for a map read in reverse too. Risk: a row that leads
// nowhere sends a skip to a rule nobody chose, or hides the row that leads.
func TestASwitchLetsARowMarkedNoneLeadNoRecord(t *testing.T) {
	t.Parallel()
	for name, plant := range map[string]func(*project.SwitchInput){
		"the map left": func(in *project.SwitchInput) {
			in.From.Maps = []model.BundleRuleMap{{Toward: "globex", Rows: []model.RuleMapRow{
				switchRow("a.2", "g.1", model.MapNone), switchRow("a.2", "g.2", model.MapSame)}}}
		},
		"the map arrived at, reversed": func(in *project.SwitchInput) {
			in.To.Maps = []model.BundleRuleMap{{Toward: "acme", Rows: []model.RuleMapRow{
				switchRow("g.1", "a.2", model.MapNone), switchRow("g.2", "a.2", model.MapSame)}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := switchInput()
			plant(&in)
			in.Skips = []model.Skip{{Rule: "a.2", In: []string{"cmd"}}}
			in.Baselines = []model.BaselineRow{{Rule: "a.2"}}
			moves := project.SwitchRecords(in)
			if len(moves.Skips) != 1 || moves.Skips[0].To != "g.2" {
				t.Errorf("the skip lines moved are %+v, want the one of a.2 moved to g.2", moves.Skips)
			}
			if len(moves.Baselines) != 1 || moves.Baselines[0].Rule != "g.2" || moves.Rekeyed != 1 || moves.Dropped != 0 {
				t.Errorf("the baselines are %+v, %d re-keyed and %d dropped, want the one of a.2 re-keyed to g.2", moves.Baselines, moves.Rekeyed, moves.Dropped)
			}
			_, sections := project.PlanSwitch(in)
			lines := sectionOf(t, sections, project.SwitchRules)
			if !hasLine(lines, "kept: a.2 is g.2") || !hasLine(lines, "new: g.1") {
				t.Errorf("the rules %q do not say that a.2 is g.2 and g.1 is new", lines)
			}
		})
	}
}

// TestASwitchWithNoMapMarksEveryMatchAGuess: with no map either side
// publishes, each rule is matched by the preset diff, every match is marked
// a guess, and a rule it matches to nothing is gone; the plan names the
// preset diff. A guess re-keys no skip and no baseline (S71), and drops none:
// each baseline stays, the plan saying which rule it might be, and its file is
// not written. Risk: a guess shown as a mapping, a yes that leaves out a rule
// nobody chose, or a debt no check mentions again.
func TestASwitchWithNoMapMarksEveryMatchAGuess(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.Skips = []model.Skip{{Rule: "a.2", In: []string{"cmd"}}}
	in.Baselines = []model.BaselineRow{
		{Rule: "a.1", Tool: "golangci-lint", Count: 4}, {Rule: "a.3", Tool: "golangci-lint", Count: 2},
		{Rule: "x.1", Tool: "golangci-lint", Count: 1},
	}
	in.BaselinesFile = ".gragas/baseline.jsonl"
	in.Guess = func(left model.Rule, _ []model.Rule) (model.RuleID, model.MapMark, bool) {
		switch left.ID {
		case "a.1":
			return "g.1", model.MapSame, true
		case "a.2":
			return "g.2", "", true
		}
		return "", "", false
	}
	delta, sections := project.PlanSwitch(in)
	if src := sectionOf(t, sections, project.SwitchMap); !hasLine(src, "no rule map", project.PresetDiff, "every match is a guess") {
		t.Errorf("the map section %q does not name the preset diff", src)
	}
	lines := sectionOf(t, sections, project.SwitchRules)
	for _, want := range [][]string{{"a guess, kept: a.1 is g.1"}, {"a guess, not compared: a.2 becomes g.2"}, {"gone: a.3"}, {"gone: a.4"}, {"new: g.3"}} {
		if !hasLine(lines, want...) {
			t.Errorf("the rules %q lack a line saying %q", lines, want)
		}
	}
	if hasLine(lines, "kept: a.1 is g.1") && !hasLine(lines, "a guess, kept: a.1") {
		t.Errorf("a guess is shown as a mapping: %q", lines)
	}
	moved := sectionOf(t, sections, project.SwitchRekeyed)
	for _, want := range []string{
		"skip of a.2 for cmd: orphaned, and kept: a guess says a.2 is g.2, and no rule map does",
		"baseline of a.1 (golangci-lint): kept: a guess says a.1 is g.1, and no rule map does",
		"baseline of a.3 (golangci-lint): kept: a guess finds nothing in globex 2.0.0 for a.3, and no rule map says there is none",
		"baseline of x.1 (golangci-lint): kept: acme 1.2.0 holds no rule x.1 in force",
	} {
		if !slices.Contains(moved, want) {
			t.Errorf("the records %q lack the line %q", moved, want)
		}
	}
	if hasLine(moved, "re-keyed") || hasLine(moved, "dropped") {
		t.Errorf("a guess moves a record: %q", moved)
	}
	if got := project.SwitchRecords(in); !slices.Equal(got.Baselines, in.Baselines) || got.Rekeyed+got.Dropped != 0 {
		t.Errorf("after a guess the baselines are %+v, want them as they were", got)
	}
	if got := sectionOf(t, sections, project.SwitchWritten); hasLine(got, "baselines") {
		t.Errorf("a guess writes the baselines file: %q", got)
	}
	if slices.ContainsFunc(delta.Changes, func(c model.Change) bool { return strings.HasPrefix(c.Entity, "baseline:") }) {
		t.Errorf("a guess changes a baseline: %+v", delta.Changes)
	}
	in.Guess = nil
	_, sections = project.PlanSwitch(in)
	if lines := sectionOf(t, sections, project.SwitchRules); !hasLine(lines, "gone: a.1") || hasLine(lines, "guess,") {
		t.Errorf("with no preset diff, the rules %q are not all gone", lines)
	}
}

// TestASwitchReKeysOrOrphansTheRecords: a skip of a rule that arrives under
// another id is re-keyed, one of a rule gone, or that the release left does
// not hold, is orphaned; one whose rule keeps its id is not listed; a skip by
// an alias is found by it. A baseline is re-keyed the same way, dropped where
// the map has nothing arrive at its rule, and kept where the release left does
// not hold that rule, of which the map says nothing. The
// delta moves the pin and the lock and holds each record that changes, and what
// the yes writes from is the same: a line that stays is no change. Risk: a skip
// the switch strands left out of the plan, so it is found orphaned only after.
func TestASwitchReKeysOrOrphansTheRecords(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Rules[0].Aliases = []model.RuleID{"old.1"}
	in.To.Rules = append(in.To.Rules, model.Rule{ID: "a.5"})
	in.From.Rules = append(in.From.Rules, model.Rule{ID: "a.5"})
	m := acmeMap()
	m.Rows = append(m.Rows, switchRow("a.5", "a.5", model.MapSame))
	in.From.Maps = []model.BundleRuleMap{m}
	in.Skips = []model.Skip{
		{Rule: "a.2", In: []string{"cmd", "tools"}},
		{Rule: "a.4", Until: "2020-01-01"},
		{Rule: "x.1", In: []string{"x"}},
		{Rule: "old.1", In: []string{"old"}},
		{Rule: "a.5", In: []string{"same"}},
		{Tag: "part:supply", Reason: "no releases"},
	}
	in.Baselines = []model.BaselineRow{
		{Rule: "a.3", Tool: "golangci-lint", Path: "a.go", Count: 4},
		{Rule: "a.3", Tool: "golangci-lint", Path: "b.go", Count: 1},
		{Rule: "a.4", Tool: "staticcheck", Path: "a.go", Count: 2},
		{Rule: "x.1", Tool: "staticcheck", Path: "a.go", Count: 7},
		{Rule: "a.1", Tool: "golangci-lint", Path: "a.go", Count: 2},
		{Rule: "old.1", Tool: "golangci-lint", Path: "a.go", Count: 3},
	}
	delta, sections := project.PlanSwitch(in)
	moved := sectionOf(t, sections, project.SwitchRekeyed)
	for _, want := range [][]string{
		{"skip of a.2 for cmd, tools", "re-keyed to g.2"},
		{"skip of a.4 for the whole project", "orphaned", "nothing in globex 2.0.0 arrives at a.4"},
		{"skip of x.1", "orphaned", "acme 1.2.0 holds no rule x.1 in force"},
		{"skip of old.1", "re-keyed to g.1"},
		{"baseline of a.3 (golangci-lint)", "re-keyed to g.3"},
		{"baseline of a.4 (staticcheck): dropped: nothing in globex 2.0.0 arrives at a.4"},
		{"baseline of x.1 (staticcheck): kept: acme 1.2.0 holds no rule x.1 in force"},
		{"baseline of old.1 (golangci-lint)", "re-keyed to g.1"},
	} {
		if !hasLine(moved, want...) {
			t.Errorf("the records moved %q lack a line saying %q", moved, want)
		}
	}
	for _, never := range []string{"a.5", "guess", "no releases", "skip of  for"} {
		if hasLine(moved, never) {
			t.Errorf("the records moved %q name %s", moved, never)
		}
	}
	want := []model.Change{
		{Entity: "pin", Field: "rulebook", Before: "acme", After: "globex"},
		{Entity: "pin", Field: "version", Before: "1.2.0", After: "2.0.0"},
		{Entity: "lock", Field: "release", Before: "acme 1.2.0", After: "globex 2.0.0"},
		{Entity: "skip:a.2", Field: "rule", Before: "a.2", After: "g.2"},
		{Entity: "skip:old.1", Field: "rule", Before: "old.1", After: "g.1"},
		{Entity: "baseline:golangci-lint:a.3", Field: "rule", Before: "a.3", After: "g.3"},
		{Entity: "baseline:staticcheck:a.4", Before: "a.4"},
		{Entity: "baseline:golangci-lint:a.1", Field: "rule", Before: "a.1", After: "g.1"},
		{Entity: "baseline:golangci-lint:old.1", Field: "rule", Before: "old.1", After: "g.1"},
	}
	if !slices.Equal(delta.Changes, want) {
		t.Errorf("the delta %+v, want %+v", delta.Changes, want)
	}
	got := project.SwitchRecords(in)
	if len(got.Skips) != 2 || got.Skips[0].At != 0 || got.Skips[0].To != "g.2" || got.Skips[1].At != 3 || got.Skips[1].To != "g.1" {
		t.Errorf("the skips re-keyed are %+v, want the first to g.2 and the fourth to g.1", got.Skips)
	}
	// the two rows that meet under g.1 in one file are one row of their sum
	if want := []model.BaselineRow{
		{Rule: "g.3", Tool: "golangci-lint", Path: "a.go", Count: 4}, {Rule: "g.3", Tool: "golangci-lint", Path: "b.go", Count: 1},
		{Rule: "x.1", Tool: "staticcheck", Path: "a.go", Count: 7}, {Rule: "g.1", Tool: "golangci-lint", Path: "a.go", Count: 5},
	}; !slices.Equal(got.Baselines, want) {
		t.Errorf("the baselines after it are %+v, want %+v", got.Baselines, want)
	}
	if in.Baselines[0].Rule != "a.3" {
		t.Error("the project's own baselines were changed in place")
	}
}

// TestASwitchNamesWhatItMatchedTheRulesBy: the lock's provenance gets the name
// of the rulebook that published the map used, and "preset diff" where neither
// did, also over a match by guess. Risk: a guess that the lock calls a mapping.
func TestASwitchNamesWhatItMatchedTheRulesBy(t *testing.T) {
	t.Parallel()
	reversed := model.BundleRuleMap{Toward: "acme", Rows: []model.RuleMapRow{switchRow("g.1", "a.1", model.MapSame)}}
	for name, tc := range map[string]struct {
		from, to []model.BundleRuleMap
		want     string
	}{
		"the map left":       {[]model.BundleRuleMap{acmeMap()}, []model.BundleRuleMap{reversed}, "acme"},
		"the map arrived at": {nil, []model.BundleRuleMap{reversed}, "globex"},
		"no map":             {nil, nil, project.PresetDiff},
	} {
		in := switchInput()
		in.From.Maps, in.To.Maps = tc.from, tc.to
		in.Guess = func(left model.Rule, _ []model.Rule) (model.RuleID, model.MapMark, bool) {
			return "g.1", model.MapSame, left.ID == "a.1"
		}
		if got := project.SwitchRecords(in).Map; got != tc.want {
			t.Errorf("%s: the rules were matched by %q, want %q", name, got, tc.want)
		}
	}
}

// TestASwitchNamesEachFileItWrites: the plan names each file of the project the
// yes writes and what it holds then, and no file that stays as it is. Risk: a
// yes that writes a file the plan never named.
func TestASwitchNamesEachFileItWrites(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.Fingerprint, in.Behind = "sha256:11", "which its tag states"
	in.Files = project.UpgradeFiles{Pin: ".gragas/pin.json", State: ".gragas/state.json", Lock: ".gragas/lock.json", History: ".gragas/history.jsonl"}
	in.BaselinesFile = ".gragas/baseline.jsonl"
	in.Baselines = []model.BaselineRow{{Rule: "a.1", Tool: "golangci-lint"}, {Rule: "a.4", Tool: "golangci-lint"}}
	in.Skips = []model.Skip{{Rule: "a.2"}, {Rule: "a.4"}}
	in.Publishers = &project.PublishersMove{File: in.Files.Pin, From: []string{"left"}, To: []string{"arrived"}}
	in.Placed = project.Placing{Targets: []model.Target{{Path: "x"}}, Changes: []model.Change{{Entity: "file:x"}}, Lines: []string{"x: written"}}
	rows := func(maps ...model.BundleRuleMap) ([]string, []string, []model.Change) {
		in.From.Maps = maps
		delta, sections := project.PlanSwitch(in)
		if got := sectionOf(t, sections, project.UpgradePlaced); !slices.Equal(got, in.Placed.Lines) {
			t.Errorf("the placed files are %q, want %q", got, in.Placed.Lines)
		}
		return sectionOf(t, sections, project.SwitchWritten), sectionOf(t, sections, project.SwitchMap), delta.Changes
	}
	end := []string{
		".gragas/state.json: what the source withdraws, as read today",
		".gragas/pin.json: release 2.0.0 of globex",
		".gragas/pin.json: the publishers this yes takes",
		"1 placed file, named below",
		".gragas/lock.json: release 2.0.0 of globex, its commit, its fingerprint and the digest of each of its files",
		".gragas/history.jsonl: one line for this yes",
	}
	got, held, changes := rows(acmeMap())
	if want := append([]string{".gragas/baseline.jsonl: 1 baseline re-keyed, 1 dropped", ".gragas/pin.json: 1 skip re-keyed"}, end...); !slices.Equal(got, want) {
		t.Errorf("with a map the plan writes\n%q\nwant\n%q", got, want)
	}
	if !hasLine(held, "release 2.0.0 of globex is held to fingerprint sha256:11, which its tag states") {
		t.Errorf("the plan %q does not say what the target is held to", held)
	}
	for _, want := range []model.Change{in.Publishers.Change(), in.Placed.Changes[0]} {
		if !slices.Contains(changes, want) {
			t.Errorf("the delta %+v lacks %+v", changes, want)
		}
	}
	if got, _, _ = rows(); !slices.Equal(got, end) {
		t.Errorf("with no map the plan writes %q", got)
	}
	in.Baselines = nil
	if got, _, _ = rows(acmeMap()); hasLine(got, "baselines") {
		t.Errorf("a project with no baseline has its file written: %q", got)
	}
}

// TestASwitchWithNothingToMoveListsNoRecords: a project with no skip, no
// baseline and no copy has neither section, and its rules still have theirs.
func TestASwitchWithNothingToMoveListsNoRecords(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Maps = []model.BundleRuleMap{acmeMap()}
	_, sections := project.PlanSwitch(in)
	for _, s := range sections {
		if s.Title == project.SwitchRekeyed {
			t.Errorf("an empty project has the section %q: %q", s.Title, s.Lines)
		}
	}
	if len(sectionOf(t, sections, project.SwitchRules)) != 5 {
		t.Errorf("the rules %q, want a line for each of four rules left and one new", sectionOf(t, sections, project.SwitchRules))
	}
}

// TestASwitchMovesNoRecordToARuleNotInForce: a map's row moves a skip or a
// baseline only from a rule in force to a rule in force. One that names a rule
// the target does not hold, or holds retired, moves nothing, and neither does
// one of a rule already retired in the release left; a row that names a rule by
// an id it had before is read as that rule. Risk: a line that left out nothing
// comes into force by the switch, or a record is re-keyed to no rule.
func TestASwitchMovesNoRecordToARuleNotInForce(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change     func(in *project.SwitchInput)
		skip, base string
		fresh      bool
	}{
		"both in force":               {func(*project.SwitchInput) {}, "re-keyed to g.2", "re-keyed to g.2", false},
		"the target does not hold it": {func(in *project.SwitchInput) { in.To.Rules[1].ID = "g.8" }, "orphaned, and kept: nothing in globex 2.0.0 arrives at a.2", "dropped: nothing", false},
		"the target holds it retired": {func(in *project.SwitchInput) { in.To.Rules[1].Status = model.Retired }, "orphaned, and kept: nothing in globex 2.0.0 arrives at a.2", "dropped: nothing", false},
		"it was retired already":      {func(in *project.SwitchInput) { in.From.Rules[1].Status = model.Retired }, "orphaned, and kept: acme 1.2.0 holds no rule a.2 in force", "kept: acme 1.2.0 holds no rule a.2 in force", true},
		"the target renamed it": {func(in *project.SwitchInput) {
			in.To.Rules[1] = model.Rule{ID: "g.8", Aliases: []model.RuleID{"g.2"}}
		}, "re-keyed to g.8", "re-keyed to g.8", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := switchInput()
			in.From.Maps = []model.BundleRuleMap{acmeMap()}
			in.Skips = []model.Skip{{Rule: "a.2"}}
			in.Baselines = []model.BaselineRow{{Rule: "a.2", Tool: "golangci-lint", Count: 4}}
			tc.change(&in)
			_, sections := project.PlanSwitch(in)
			moved := sectionOf(t, sections, project.SwitchRekeyed)
			if len(moved) != 2 || !hasLine(moved, "skip of a.2 for the whole project: "+tc.skip) || !hasLine(moved, "baseline of a.2 (golangci-lint): "+tc.base) {
				t.Errorf("the records moved are %q, want the skip %q and the baseline %q", moved, tc.skip, tc.base)
			}
			// g.2 is new only where nothing in force arrives at it and it is in force
			if got := hasLine(sectionOf(t, sections, project.SwitchRules), "new: g.2"); got != tc.fresh {
				t.Errorf("g.2 is called new: %t, want %t", got, tc.fresh)
			}
		})
	}
}

// TestASwitchSaysWhichSkipStaysInForceOnAnotherRule: a skip that moves to no
// rule stays, and where the target holds a rule in force under the name it
// has, the plan says it leaves that one out and that no map says it is the
// same rule; a map that does say so lists nothing. A baseline there is kept with
// the same words where only a guess matches it, and dropped where the map has
// nothing arrive. Risk: a yes given over a line called orphaned that leaves out a rule nobody
// chose.
func TestASwitchSaysWhichSkipStaysInForceOnAnotherRule(t *testing.T) {
	t.Parallel()
	guess := func(left model.Rule, _ []model.Rule) (model.RuleID, model.MapMark, bool) {
		return left.ID, model.MapSame, left.ID == "a.2"
	}
	rows := func(rows ...model.RuleMapRow) []model.BundleRuleMap {
		return []model.BundleRuleMap{{Toward: "globex", Rows: rows}}
	}
	for name, tc := range map[string]struct {
		maps      []model.BundleRuleMap
		why, base string
	}{
		"only a guess": {nil, "a guess says a.2 is a.2, and no rule map does",
			"kept, and in force: it counts for a.2 of globex 2.0.0, which no rule map says is the rule it was recorded for (a guess says a.2 is a.2, and no rule map does)"},
		"the map says none":   {rows(switchRow("a.2", "", model.MapNone)), "nothing in globex 2.0.0 arrives at a.2", "dropped: nothing in globex 2.0.0 arrives at a.2"},
		"the map names it so": {rows(switchRow("a.2", "a.2", model.MapSame)), "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := switchInput()
			in.From.Maps, in.Guess = tc.maps, guess
			in.To.Rules = append(in.To.Rules, model.Rule{ID: "a.2"})
			in.Skips = []model.Skip{{Rule: "a.2"}}
			in.Baselines = []model.BaselineRow{{Rule: "a.2", Tool: "golangci-lint", Count: 4}}
			_, sections := project.PlanSwitch(in)
			moved := sectionOf(t, sections, project.SwitchRekeyed)
			if tc.why == "" {
				if len(moved) != 0 {
					t.Errorf("a rule that keeps its id moves %q", moved)
				}
				return
			}
			if len(moved) != 2 || !hasLine(moved, "skip of a.2", "kept, and in force: it leaves out a.2 of globex 2.0.0", tc.why) || !slices.Contains(moved, "baseline of a.2 (golangci-lint): "+tc.base) {
				t.Errorf("the records moved are %q, want the skip in force, as %s, and the baseline %s", moved, tc.why, tc.base)
			}
		})
	}
}

// TestASwitchNamesEachRuleAReversedMapSendsToOne: where two rows of the
// target's map name one rule left, the plan says it becomes both, and that the
// project's records follow the first; neither is called new. A first row whose
// rule the target holds retired gives way to the next. Risk: a plan that says
// nothing arrives at a rule the map names, or a baseline dropped beside a row
// that says where it goes.
func TestASwitchNamesEachRuleAReversedMapSendsToOne(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.To.Maps = []model.BundleRuleMap{{Toward: "acme", Rows: []model.RuleMapRow{
		switchRow("g.1", "a.1", model.MapSame), switchRow("g.2", "a.1", model.MapWeaker), switchRow("g.9", "", model.MapNone),
	}}}
	in.Skips = []model.Skip{{Rule: "a.1"}}
	in.Baselines = []model.BaselineRow{{Rule: "a.1", Tool: "golangci-lint", Count: 4}}
	plan := func() (rules, moved []string) {
		_, sections := project.PlanSwitch(in)
		return sectionOf(t, sections, project.SwitchRules), sectionOf(t, sections, project.SwitchRekeyed)
	}
	rules, moved := plan()
	if want := []string{
		"kept: a.1 is g.1", "also tighter: a.1 becomes g.2, which asks more; the project's skips, lines of change and baselines of a.1 go to g.1 alone",
		"gone: a.2, which nothing in globex 2.0.0 arrives at", "gone: a.3, which nothing in globex 2.0.0 arrives at", "gone: a.4, which nothing in globex 2.0.0 arrives at",
		"new: g.3, which nothing in acme 1.2.0 arrives at", "new: g.9, which nothing in acme 1.2.0 arrives at",
	}; !slices.Equal(rules, want) {
		t.Errorf("the rules are\n%q\nwant\n%q", rules, want)
	}
	if want := []string{"skip of a.1 for the whole project: re-keyed to g.1", "baseline of a.1 (golangci-lint): re-keyed to g.1"}; !slices.Equal(moved, want) {
		t.Errorf("the records moved are %q, want %q", moved, want)
	}
	in.To.Rules[1].Status = model.Retired
	if rules, _ = plan(); !slices.Contains(rules, "kept: a.1 is g.1") || hasLine(rules, "also") {
		t.Errorf("with g.2 retired the rules are %q, want a.1 to become g.1 alone", rules)
	}
	in.To.Rules[0].Status, in.To.Rules[1].Status = model.Retired, ""
	rules, moved = plan()
	if !slices.Contains(rules, "tighter: a.1 becomes g.2, which asks more") || hasLine(rules, "also") || hasLine(rules, "new: g.2") {
		t.Errorf("with g.1 retired the rules are %q, want a.1 to become g.2", rules)
	}
	if want := []string{"skip of a.1 for the whole project: re-keyed to g.2", "baseline of a.1 (golangci-lint): re-keyed to g.2"}; !slices.Equal(moved, want) {
		t.Errorf("with g.1 retired the records moved are %q, want %q", moved, want)
	}
}
