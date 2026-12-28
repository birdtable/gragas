package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAWaiverClearsAFindingOnlyOfItsRuleUnderItsPathUntilItsDay. Risk: a
// waiver of one file clears another's, or one past its day still clears.
//
// The rulebook's checkers/rulebook-checks/test/rules.test.mjs holds a copy of
// these rows: one that changes here changes there.
func TestAWaiverClearsAFindingOnlyOfItsRuleUnderItsPathUntilItsDay(t *testing.T) {
	t.Parallel()
	const today = "2026-12-24"
	open := func(path string) model.Waiver {
		return model.Waiver{ID: "w-1", Rule: "go.err.1", Path: path, Expiry: today, State: model.WaiverActive}
	}
	expired := open("a/b.go")
	expired.Expiry = "2026-12-23"
	closed := open("a/b.go")
	closed.State = model.WaiverClosed
	for name, row := range map[string]struct {
		w    model.Waiver
		rule model.RuleID
		file string
		want project.WaiverMiss
	}{
		"the file itself, on its last day": {open("a/b.go"), "go.err.1", "a/b.go", ""},
		"a folder above it":                {open("internal/legacy"), "go.err.1", "internal/legacy/a.go", ""},
		"a folder with the same beginning": {open("internal/legacy"), "go.err.1", "internal/legacy2/a.go", project.WaiverOtherPath},
		"a pattern":                        {open("**/*_gen.go"), "go.err.1", "a/b_gen.go", ""},
		"a pattern that does not match":    {open("*.go"), "go.err.1", "a/b.go", project.WaiverOtherPath},
		"another rule":                     {open("a/b.go"), "go.err.2", "a/b.go", project.WaiverOtherRule},
		"an expired one":                   {expired, "go.err.1", "a/b.go", project.WaiverExpiredBy},
		"a closed one":                     {closed, "go.err.1", "a/b.go", project.WaiverNotOpen},
		"the whole project":                {open("**"), "go.err.1", "a/b.go", ""},
		"no file, the whole project":       {open("**/*"), "go.err.1", "", ""},
		"no file, one path":                {open("a"), "go.err.1", "", project.WaiverOtherPath},
		"a path with brackets is a name":   {open("app/[id]"), "go.err.1", "app/[id]/page.tsx", ""},
		"brackets are no class":            {open("app/[id]"), "go.err.1", "app/i/page.tsx", project.WaiverOtherPath},
	} {
		if got := project.WaiverMisses(row.w, row.rule, row.file, today); got != row.want {
			t.Errorf("%s: %q, want %q", name, got, row.want)
		}
	}
	for _, w := range []model.Waiver{expired, open("a/b.go")} {
		if got := project.WaiverMisses(w, "go.err.1", "a/b.go", ""); got != project.WaiverNoDay {
			t.Errorf("no date, expiry %s: %q, want %q", w.Expiry, got, project.WaiverNoDay)
		}
	}
	for path, want := range map[string]bool{".": true, "**": true, "**/*": true, "*/**": true, "**/?*": true, "?*/**": true, "*": false, "*/*/**": false, "a/**": false, "**/***": false} {
		if got := project.WaiverOfWholeProject(path); got != want {
			t.Errorf("whole project %q: %t, want %t", path, got, want)
		}
	}
}

// TestAWaiverAtAPathNamesThatPathAlone: a finding about a file that runs a
// check is cleared by an open waiver of its rule at that very path. Risk: a
// wider waiver silently clears it.
func TestAWaiverAtAPathNamesThatPathAlone(t *testing.T) {
	t.Parallel()
	const today = "2026-12-24"
	open := func(path string) []model.Waiver {
		return []model.Waiver{{ID: "w-1", Rule: "go.err.1", Path: path, Expiry: today, State: model.WaiverActive}}
	}
	for path, want := range map[string]bool{"scripts/lint.sh": true, "scripts": false, "**": false, ".": false, "scripts/*.sh": false} {
		if got := project.WaivedAt(open(path), "go.err.1", "scripts/lint.sh", today); got != want {
			t.Errorf("a waiver of %q: WaivedAt = %t, want %t", path, got, want)
		}
	}
	if project.WaivedAt(open("scripts/lint.sh"), "go.err.2", "scripts/lint.sh", today) {
		t.Error("another rule's waiver clears it")
	}
}
