package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestASwitchNamesACheckLostOrQuieterWhereCheckWouldSee: a.1 and a.2 become
// g.1, and a line, an own rule or the rule itself puts g.1 out of force, in
// some folders or in all. The plan names each check lost there and each that
// gets quieter.
// Planted failure: a check switched off by a yes that named no loss.
func TestASwitchNamesACheckLostOrQuieterWhereCheckWouldSee(t *testing.T) {
	t.Parallel()
	both := func(in *project.SwitchInput) {
		in.From.Maps = []model.BundleRuleMap{{Toward: "globex", Rows: []model.RuleMapRow{
			switchRow("a.1", "g.1", model.MapSame), switchRow("a.2", "g.1", model.MapSame)}}}
	}
	one := func(in *project.SwitchInput) { in.From.Maps = []model.BundleRuleMap{acmeMap()} }
	for name, tc := range map[string]struct {
		pairs  func(*project.SwitchInput)
		change func(*project.SwitchInput)
		want   []string
	}{
		"a skip in a folder": {both, func(in *project.SwitchInput) {
			in.Skips = []model.Skip{{Rule: "a.1", In: []string{"internal/legacy"}}}
		}, []string{"lost in internal/legacy: a.2, as g.1 is left out by the skip of a.1"}},
		"a skip of a subject": {both, func(in *project.SwitchInput) {
			in.To.Rules[0].Tags = []model.RuleTag{{Dimension: model.SubjectDimension, Tag: model.SubjectDimension + ".errors"}}
			in.Skips = []model.Skip{{Subject: "errors"}}
		}, []string{"lost: a.1, as g.1 is left out by the skip of subject errors", "lost: a.2, as g.1 is left out by the skip of subject errors"}},
		"a take": {both, func(in *project.SwitchInput) {
			in.Is.Take = []model.Take{{Rule: "g.3"}}
		}, []string{"lost: a.1, as g.1 is not taken", "lost: a.2, as g.1 is not taken"}},
		"an own rule that replaces": {both, func(in *project.SwitchInput) {
			in.OwnRules = []model.Rule{{ID: "app.x.1", Status: model.Active, Replaces: &model.Replaces{Rule: "a.1"}}}
		}, []string{"lost: a.2, as g.1 is replaced by app.x.1"}},
		"a level in a folder": {one, func(in *project.SwitchInput) {
			in.Levels = []model.PinLevel{{For: "rule:g.2", Is: model.LoudWarn, In: []string{"cmd"}}}
		}, []string{"quieter in cmd: a.2 was at the release's own level, and g.2 is at warn"}},
		"an arrival that is proposed": {one, func(in *project.SwitchInput) {
			in.To.Rules[1].Status = model.Proposed
		}, []string{"lost: a.2, as g.2 is proposed"}},
		"a package's skip": {both, inLib(model.Pin{Skips: []model.Skip{{Rule: "a.1"}}}),
			[]string{"lost in lib: a.2, as g.1 is left out by the skip of a.1"}},
		"a package's lift": {one, func(in *project.SwitchInput) {
			in.Skips = []model.Skip{{Rule: "a.4"}}
			inLib(model.Pin{Skips: []model.Skip{{Rule: "a.4", Lift: true}}})(in)
		}, []string{"lost: a.4, which no rule of globex 2.0.0 takes"}},
		"a package's take": {one, func(in *project.SwitchInput) {
			root := []model.Take{{Rule: "a.1"}, {Rule: "a.2"}, {Rule: "a.3"}}
			inLibOf(model.Pin{Take: root}, model.Pin{Take: []model.Take{{Rule: "a.4"}}})(in)
		}, []string{"lost: a.4, which no rule of globex 2.0.0 takes"}},
		"a package's level": {one, inLib(model.Pin{Levels: []model.PinLevel{{For: "rule:g.2", Is: model.LoudWarn}}}),
			[]string{"quieter in lib: a.2 was at the release's own level, and g.2 is at warn"}},
		"an arrival out of scope": {one, func(in *project.SwitchInput) {
			in.To.Rules[1].Scope = &model.RuleScope{Parts: []string{"web"}}
			units := []project.SwitchUnit{{Scope: project.Scope{Parts: []string{"a", "g"}}}}
			in.Was.Units, in.Is.Units = units, units
		}, []string{"lost: a.2, as g.2 does not apply"}},
	} {
		in := switchInput()
		tc.pairs(&in)
		tc.change(&in)
		_, sections := project.PlanSwitch(in)
		got := sectionOf(t, sections, project.SwitchChecks)
		for _, want := range tc.want {
			if !slices.Contains(got, want) {
				t.Errorf("%s: the checks %q lack %q", name, got, want)
			}
		}
		if name == "an arrival that is proposed" && slices.Contains(got, "gained: g.2") {
			t.Errorf("%s: a proposed rule is called gained: %q", name, got)
		}
	}
}

// inLibOf reads both sides of a switch with the project's pin root and the pin
// of its package lib.
func inLibOf(root, lib model.Pin) func(*project.SwitchInput) {
	return func(in *project.SwitchInput) {
		l := project.Loaded{Pin: root}
		pins := []project.PackagePin{{Folder: "lib", Path: "lib/" + pinName, Pin: lib}}
		in.Was = project.ReadingOf(l, pins, in.From.Rules)
		in.Is = project.ReadingOf(l, pins, in.To.Rules)
		l.Packages = pins
		in.Levels = l.Levels()
	}
}

// inLib is inLibOf with no line in the project's pin.
func inLib(lib model.Pin) func(*project.SwitchInput) { return inLibOf(model.Pin{}, lib) }
