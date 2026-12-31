package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleUnderASkipReadsLeftOut holds a rule's verdict to the pin's lines of
// skip on the day asked.
// Planted failures: a line that has ended still leaves the rule out, or a line
// with in leaves it out of every path.
func TestARuleUnderASkipReadsLeftOut(t *testing.T) {
	t.Parallel()
	ends := model.Skip{Rule: "go.errors.1", Reason: "Why.", Owner: "o", Until: "2026-06-01"}
	for name, c := range map[string]struct {
		skip        model.Skip
		day         string
		whole       project.Verdict
		in, out     project.Verdict
		wholeSaidAs string
	}{
		"no until, no reason":  {model.Skip{Rule: "go.errors.1"}, "", project.LeftOut, project.LeftOut, project.LeftOut, project.NoReason},
		"on its last day":      {ends, "2026-06-01", project.LeftOut, project.LeftOut, project.LeftOut, "Why."},
		"after its last day":   {ends, "2026-06-02", project.InScope, project.InScope, project.InScope, ""},
		"with no day to judge": {ends, "", project.InScope, project.InScope, project.InScope, ""},
		"in a folder":          {model.Skip{Rule: "go.errors.1", In: []string{"old"}}, "", project.InScope, project.LeftOut, project.InScope, ""},
		"another rule":         {model.Skip{Rule: "go.errors.2"}, "", project.InScope, project.InScope, project.InScope, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := project.ScopeFrom([]string{"part:go"}).Under("svc", nil, []model.Skip{c.skip}, c.day)
			a := s.Applies(model.Rule{ID: "go.errors.1"})
			if a.Verdict != c.whole || a.By.Reason != c.wholeSaidAs {
				t.Errorf("verdict %v %q, want %v %q", a.Verdict, a.By.Reason, c.whole, c.wholeSaidAs)
			}
			for file, want := range map[string]project.Verdict{"svc/old/a.go": c.in, "svc/new/a.go": c.out} {
				if got := a.File(file, nil); got != want {
					t.Errorf("%s: verdict %v, want %v", file, got, want)
				}
			}
		})
	}
}
