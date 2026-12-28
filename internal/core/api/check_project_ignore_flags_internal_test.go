package coreapi

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestAHookOrCILineThatNamesAnIgnoreListIsAFinding. Risk: the flag is passed
// in a workflow or a project's own hook, and nothing says so.
func TestAHookOrCILineThatNamesAnIgnoreListIsAFinding(t *testing.T) {
	t.Parallel()
	a := RepoAudit{
		Folder: "app", Hooks: []string{"hooks/pre-push", ".ci/*.yml"}, Counting: []Counting{{Tool: "scan", IgnoreFlags: []string{"-i"}}},
		Src: readFS{fstest.MapFS{
			"app/hooks/pre-push": {Data: []byte("scan -i x\n")},
			".ci/a.yml":          {Data: []byte("run: scan -i x\n")},
			"other.sh":           {Data: []byte("scan -i x\n")},
		}},
	}
	lines := &ignoreLines{}
	lines.flagged(context.Background(), a, []audit.Tracked{{Path: ".ci/a.yml"}, {Path: "app/hooks/pre-push"}, {Path: "other.sh"}})
	s := suppressions{
		rules: []model.Rule{{ID: "sec.a.1", Strength: model.Must, Status: model.Active}},
		bound: []audit.Binding{{Rule: "sec.a.1", Tool: "scan", Key: "key-a"}},
		today: "2026-12-24", folder: "app", say: func(s string) string { return s },
	}
	var got []string
	for _, f := range flagChecks(s, lines, model.ProjectCheck{}).Findings {
		got = append(got, f.Msg)
	}
	if len(got) != 2 || !strings.Contains(got[0], "passes -i") {
		t.Errorf("findings %q", got)
	}
	// only the flag's own file, by its path from the project's folder, clears
	// it; .ci is outside that folder, so no path names it
	for path, want := range map[string]int{".": 2, "hooks": 2, "hooks/*": 2, ".ci/a.yml": 2, "hooks/pre-push": 1} {
		s.skips = []model.Skip{skipAt("sec.a.1", path, "2027-01-01")}
		if out := flagChecks(s, lines, model.ProjectCheck{}).Findings; len(out) != want {
			t.Errorf("under a waiver of %s: %v, want %d", path, out, want)
		}
	}
	s.skips = []model.Skip{forGood(skipAt("sec.a.1", "hooks/pre-push", "2027-01-01"))}
	if out := flagChecks(s, lines, model.ProjectCheck{}).Findings; len(out) != 2 {
		t.Errorf("under a line with no until: %v, want 2", out)
	}
	folded := &ignoreLines{}
	folded.passes(a.Counting, ".ci/b.yml", "jobs:\n  x:\n    run: >-\n      scan dir\n      -i x\n")
	if len(folded.flags) != 1 || folded.flags[0].Line != 5 {
		t.Errorf("a folded command: %+v", folded.flags)
	}
}

// TestAWaiverOfAProjectInAFolderTakesItsOwnPaths. Risk: the folder is written
// twice, so no waiver of a path clears an ignore comment or a line.
func TestAWaiverOfAProjectInAFolderTakesItsOwnPaths(t *testing.T) {
	t.Parallel()
	rows := []Reader{{Tool: "scan", Kind: kindCountOnly, Directive: "noscan", Ignores: []string{".scanignore"}, Lists: map[string]string{".scanignore": listFingerprint}}}
	waiver := func(path string) []model.Skip { return []model.Skip{skipAt("sec.a.1", path, "2027-01-01")} }
	s := suppressions{
		rows:  rows,
		rules: []model.Rule{{ID: "sec.a.1", Strength: model.Must, Status: model.Active}},
		bound: []audit.Binding{{Rule: "sec.a.1", Tool: "scan", Key: "key-a"}},
		today: "2026-12-24", folder: "app", say: func(s string) string { return s },
	}
	count := audit.NewCounter(countings(Countings(rows)))
	line := func(doc, text string) audit.Counted { return count(audit.Doc{Path: doc, Text: text})[0] }
	comment := line("app/a.go", "package a //noscan w-1\n")
	print := line("app/.scanignore", "app/a.env:key-a:3\n")
	outside := line("b.go", "package b //noscan w-1\n")
	for name, c := range map[string]struct {
		line audit.Counted
		at   string
		want bool
	}{
		"a comment":                  {comment, "a.go", true},
		"a comment, from the root":   {comment, "app/a.go", false},
		"a fingerprint":              {print, "a.env", true},
		"a fingerprint, from root":   {print, "app/a.env", false},
		"outside, its own path":      {outside, "b.go", false},
		"outside, the whole project": {outside, ".", true},
		"an outside fingerprint":     {line(".scanignore", "b.env:key-a:3\n"), ".", true},
	} {
		with := s
		with.skips = waiver(c.at)
		if got := with.clears(c.line); got != c.want {
			t.Errorf("%s: clears %v, want %v", name, got, c.want)
		}
	}
	out := suppressionChecks(s, &ignoreLines{New: []audit.Counted{comment}}, model.ProjectCheck{}).Findings
	if len(out) != 1 || out[0].File != "app/a.go" {
		t.Errorf("findings %v", out)
	}
	// the way out that is printed is one that works
	out = suppressionChecks(s, &ignoreLines{New: []audit.Counted{line(".scanignore", "b.env:key-a:3\n")}}, model.ProjectCheck{}).Findings
	if len(out) != 1 || !strings.Contains(out[0].Fix, "gragas waive sec.a.1 --path .") {
		t.Errorf("a fingerprint of a file outside the folder: %+v", out)
	}
}
