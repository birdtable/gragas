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

// TestASwitchWithNoMapMarksEveryMatchAGuess: with no map either side
// publishes, each rule is matched by the preset diff, every match is marked
// a guess, and a rule it matches to nothing is gone; the plan names the
// preset diff. Risk: a guess shown as a mapping.
func TestASwitchWithNoMapMarksEveryMatchAGuess(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.Waivers = []model.Waiver{{ID: "w-1", Rule: "a.2", Path: "cmd/"}}
	in.Guess = func(left model.Rule, _ []model.Rule) (model.RuleID, model.MapMark, bool) {
		switch left.ID {
		case "a.1":
			return "g.1", model.MapSame, true
		case "a.2":
			return "g.2", "", true
		}
		return "", "", false
	}
	_, sections := project.PlanSwitch(in)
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
	if moved := sectionOf(t, sections, project.SwitchRekeyed); !hasLine(moved, "waiver w-1", "re-keyed to g.2, a guess") {
		t.Errorf("the waivers moved %q do not mark the guess", moved)
	}
	in.Guess = nil
	_, sections = project.PlanSwitch(in)
	if lines := sectionOf(t, sections, project.SwitchRules); !hasLine(lines, "gone: a.1") || hasLine(lines, "guess,") {
		t.Errorf("with no preset diff, the rules %q are not all gone", lines)
	}
}

// TestASwitchReKeysOrOrphansTheRecords: an open waiver of a rule that
// arrives under another id is re-keyed, one of a rule gone, or that the
// release left does not hold, is orphaned; a closed one is not listed, nor
// one whose rule keeps its id; a waiver by an alias is found by it. A
// baseline is re-keyed or dropped the same way, and each copied preset is
// written again. The plan writes nothing and says so, and its delta moves
// the pin and the lock. Risk: a waiver the switch strands left out of the
// plan, so it is found orphaned only after.
func TestASwitchReKeysOrOrphansTheRecords(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Rules[0].Aliases = []model.RuleID{"old.1"}
	in.To.Rules = append(in.To.Rules, model.Rule{ID: "a.5"})
	in.From.Rules = append(in.From.Rules, model.Rule{ID: "a.5"})
	m := acmeMap()
	m.Rows = append(m.Rows, switchRow("a.5", "a.5", model.MapSame))
	in.From.Maps = []model.BundleRuleMap{m}
	in.Waivers = []model.Waiver{
		{ID: "w-1", Rule: "a.2", Path: "cmd/", State: model.WaiverActive},
		{ID: "w-2", Rule: "a.4", Path: "internal/", State: model.WaiverExpired},
		{ID: "w-3", Rule: "a.3", Path: "docs/", State: model.WaiverClosed},
		{ID: "w-4", Rule: "x.1", Path: "x/"},
		{ID: "w-5", Rule: "old.1", Path: "old/"},
		{ID: "w-6", Rule: "a.5", Path: "same/"},
	}
	in.Baselines = []model.Baseline{
		{ID: "b-1", Rule: "a.3", Tool: "golangci-lint", Count: 4},
		{ID: "b-2", Rule: "a.4", Tool: "staticcheck", Count: 2},
	}
	in.Copied = []model.Digested{{Name: ".golangci.yml", Digest: "sha256:aa"}}
	delta, sections := project.PlanSwitch(in)
	moved := sectionOf(t, sections, project.SwitchRekeyed)
	for _, want := range [][]string{
		{"waiver w-1 of a.2 for cmd/", "re-keyed to g.2"},
		{"waiver w-2 of a.4", "orphaned", "nothing in globex 2.0.0 arrives at a.4"},
		{"waiver w-4 of x.1", "orphaned", "acme 1.2.0 holds no rule x.1"},
		{"waiver w-5 of old.1", "re-keyed to g.1"},
		{"baseline b-1 of a.3 (golangci-lint)", "re-keyed to g.3"},
		{"baseline b-2 of a.4 (staticcheck)", "dropped"},
	} {
		if !hasLine(moved, want...) {
			t.Errorf("the records moved %q lack a line saying %q", moved, want)
		}
	}
	for _, never := range []string{"w-3", "w-6", "guess"} {
		if hasLine(moved, never) {
			t.Errorf("the records moved %q name %s", moved, never)
		}
	}
	if copies := sectionOf(t, sections, project.SwitchCopies); !hasLine(copies, ".golangci.yml", "written again from globex 2.0.0") {
		t.Errorf("the copies %q do not name the copied preset", copies)
	}
	if written := sectionOf(t, sections, project.SwitchWritten); !hasLine(written, "nothing") {
		t.Errorf("what is written %q does not say nothing", written)
	}
	want := []model.Change{
		{Entity: "pin", Field: "rulebook", Before: "acme", After: "globex"},
		{Entity: "pin", Field: "version", Before: "1.2.0", After: "2.0.0"},
		{Entity: "lock", Field: "release", Before: "acme 1.2.0", After: "globex 2.0.0"},
	}
	if !slices.Equal(delta.Changes, want) {
		t.Errorf("the delta %+v, want %+v", delta.Changes, want)
	}
}

// TestASwitchWithNothingToMoveListsNoRecords: a project with no waiver, no
// baseline and no copy has neither section, and its rules still have theirs.
func TestASwitchWithNothingToMoveListsNoRecords(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Maps = []model.BundleRuleMap{acmeMap()}
	_, sections := project.PlanSwitch(in)
	for _, s := range sections {
		if s.Title == project.SwitchRekeyed || s.Title == project.SwitchCopies {
			t.Errorf("an empty project has the section %q: %q", s.Title, s.Lines)
		}
	}
	if len(sectionOf(t, sections, project.SwitchRules)) != 5 {
		t.Errorf("the rules %q, want a line for each of four rules left and one new", sectionOf(t, sections, project.SwitchRules))
	}
}
