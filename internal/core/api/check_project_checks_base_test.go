package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestACheckOfTheProjectsTakenOutSinceTheMergeBaseIsAFinding(t *testing.T) {
	t.Parallel()
	const file = ".gragas/checks.json"
	base := `{"checks":[{"command":"sh run.sh","rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	had := &model.HeldChecks{Format: 1, Checks: []model.HeldCheck{{Rule: "go.errors.1", Command: "sh other.sh", Wired: model.HeldWired{File: ".husky/pre-push"}}}}
	for claim, c := range map[string]struct {
		now  *model.HeldChecks
		want int
	}{
		"a check written otherwise is no finding": {had, 0},
		"the file taken out is a finding":         {nil, 1},
	} {
		files := map[string]string{"a.go": "package p\n", ".husky/pre-push": "sh other.sh\n"}
		w, l := projectOf(t, layoutRule(`[]`), files, "go")
		l.Records.Checks = c.now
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
		n := 0
		for _, f := range got.Findings {
			if strings.Contains(f.Msg, "at the merge base") {
				n++
			}
		}
		if n != c.want {
			t.Errorf("%s: %+v", claim, got.Findings)
		}
	}
}

// Planted failure: a check of the project's own for a rule bound to the key
// tiers is taken out of a tree with no go.mod, and nothing says so.
func TestACheckOfATiersRuleTakenOutWhereTheContractIsNotInPlayIsAFinding(t *testing.T) {
	t.Parallel()
	const file = ".gragas/checks.json"
	base := `{"checks":[{"command":"sh run.sh","rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	files := map[string]string{"a.go": "package p\n", ".husky/pre-push": "sh other.sh\n"}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "gragas", "tiers")), files, "go")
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
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "at the merge base") }) {
		t.Errorf("no finding: %+v", got.Findings)
	}
}
