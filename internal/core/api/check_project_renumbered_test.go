package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARowUnderARulesOldIDHoldsAfterTheRuleIsRenumbered: the project's checks
// file, here and at the merge base, names the id the rule had before. Planted
// failure: the row read by its raw id, as a row of a rule that is gone.
func TestARowUnderARulesOldIDHoldsAfterTheRuleIsRenumbered(t *testing.T) {
	t.Parallel()
	const file = ".gragas/checks.json"
	base := `{"checks":[{"command":"sh run.sh","rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	files := map[string]string{"a.go": "package p\n", ".husky/pre-push": "sh run.sh\n"}
	now := changed(rule("go.errors.2", "active", "gragas", "tiers"), func(r *model.Rule) { r.Aliases = []model.RuleID{"go.errors.1"} })
	w, l := projectOf(t, goRules(now), files, "go")
	l.Records.Checks = &model.HeldChecks{Format: 1, Checks: []model.HeldCheck{{Rule: "go.errors.1", Command: "sh run.sh", Wired: model.HeldWired{File: ".husky/pre-push"}}}}
	w.SeedRepo(l.Root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{file: base}}}})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.BaseRef, a.Files.Checks = "origin/main", file
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, "go.errors.1") || strings.Contains(f.Msg, "at the merge base") {
			t.Errorf("a finding: %s", f.Msg)
		}
	}
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "go.errors.1") {
			t.Errorf("not checked: %s", n.Msg)
		}
	}
}

// TestAnExemptionUnderARulesOldIDStandsForTheRule: the exemptions file names
// the id the rule had before. Planted failure: the row said to name no active
// rule.
func TestAnExemptionUnderARulesOldIDStandsForTheRule(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a.go": "package p\n",
		"gate/exemptions.json": `{"exemptions":[{"rule":"go.errors.1","reason":"r","owner":"o","expires":"2027-01-31"}]}` + "\n"}
	now := changed(rule("go.errors.2", "active", "gragas", "tiers"), func(r *model.Rule) { r.Aliases = []model.RuleID{"go.errors.1"} })
	w, l := projectOf(t, goRules(now), files, "go")
	got, err := checkIn(t, w, l, tracked(t, w, l, files))
	if err != nil {
		t.Fatal(err)
	}
	if found := ofKind(got, model.GateExemption); len(found) != 0 {
		t.Errorf("findings of the row: %+v", found)
	}
}
