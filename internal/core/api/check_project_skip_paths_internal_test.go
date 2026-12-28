package coreapi

import (
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// A path of in that the project does not hold orphans the line, whatever its
// until says, and a path it holds does not.
func TestASkipOfAPathTheProjectDoesNotHoldIsOrphaned(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{"src/gen/a.go": {Data: []byte("a")}}
	rules := []model.Rule{{ID: "a.b.1"}}
	for _, c := range []struct {
		at, until string
		orphaned  bool
	}{
		{"src", "", false},
		{"src/gen", "2030-01-01", false},
		{"src/gen/a.go", "", false},
		{"gen", "", true},
		{"Src", "", true},
		{"src/gen/b.go", "2030-01-01", true},
		{"src/gen/a.go/x", "", true},
	} {
		l := project.Loaded{PinPath: ".gragas/pin.json"}
		l.Pin.Skips = []model.Skip{{Rule: "a.b.1", In: []string{"src", c.at}, Until: c.until, Line: 3}}
		out := skipPathChecks(repo, l, rules, excused{today: "2026-01-01"}, func(string) (bool, error) { return false, nil }, model.ProjectCheck{})
		if got := len(out.Findings) == 1; got != c.orphaned || len(out.Findings) > 1 {
			t.Errorf("in %q: findings %v, want orphaned %v", c.at, out.Findings, c.orphaned)
		}
	}
}

// A skip of a retired rule with a successor is listed as redundant and leaves
// neither rule out of the sum.
func TestASkipOfAReplacedRuleCountsItsSuccessor(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "a.b.1", Status: model.Retired, ReplacedBy: "a.b.2"}, {ID: "a.b.2"}}
	l := project.Loaded{PinPath: ".gragas/pin.json"}
	l.Pin.Skips = project.SkipsByRuleID([]model.Skip{{Rule: "a.b.1", Line: 3}}, rules)
	out := skipChecks(l, rules, "2026-01-01", model.ProjectCheck{})
	if len(out.Findings) != 0 || len(out.Exempt) != 1 || out.Exempt[0] != "skip of a.b.1: redundant, as the rule is retired" {
		t.Errorf("check says %q and finds %v", out.Exempt, out.Findings)
	}
	if leftOutForGood(l.Pin.Skips, "a.b.2") {
		t.Error("the successor is left out of the sum")
	}
}

// A line with no until is listed with where it leaves the rule out and its
// reason as the pin's own words, so neither reads as check's.
func TestASkipWithNoUntilSaysWhereAndWhoseReason(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "a.b.1"}}
	for _, tc := range []struct {
		skip model.Skip
		want string
	}{
		{model.Skip{Rule: "a.b.1"}, "skip of a.b.1: left out in the whole project for as long as the line stands: no reason given"},
		{model.Skip{Rule: "a.b.1", In: []string{"x"}, Reason: "Old code."}, `skip of a.b.1: left out in 1 place for as long as the line stands: the pin's reason is "Old code."`},
		{model.Skip{Rule: "a.b.1", In: []string{"x", "y"}}, "skip of a.b.1: left out in 2 places for as long as the line stands: no reason given"},
	} {
		l := project.Loaded{PinPath: ".gragas/pin.json"}
		l.Pin.Skips = []model.Skip{tc.skip}
		out := skipChecks(l, rules, "2026-01-01", model.ProjectCheck{})
		if len(out.Exempt) != 1 || out.Exempt[0] != tc.want {
			t.Errorf("check says %q, want %q", out.Exempt, tc.want)
		}
	}
}

// In a project below the repository's root a skip's path starts at the
// project's folder.
func TestASkipsPathStartsAtTheProjectsFolder(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{"svc/legacy/a.go": {Data: []byte("a")}, "atroot/a.go": {Data: []byte("a")}}
	for at, orphaned := range map[string]bool{"legacy": false, "atroot": true, "svc": true} {
		l := project.Loaded{PinPath: "svc/.gragas/pin.json", Folder: "svc"}
		l.Pin.Skips = []model.Skip{{Rule: "a.b.1", In: []string{at}, Line: 3}}
		out := skipPathChecks(repo, l, []model.Rule{{ID: "a.b.1"}}, excused{today: "2026-01-01"}, func(string) (bool, error) { return false, nil }, model.ProjectCheck{})
		if got := len(out.Findings) == 1; got != orphaned {
			t.Errorf("in %q: findings %v, want orphaned %v", at, out.Findings, orphaned)
		}
	}
}
