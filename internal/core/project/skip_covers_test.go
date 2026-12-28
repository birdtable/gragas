package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestASkipClearsItsRuleInItsFoldersToItsDay: a skip holds its rule, in its
// folders cut at a whole step, up to and on its last day. Risk: a rule left off
// past its day, or in a folder nobody named.
func TestASkipClearsItsRuleInItsFoldersToItsDay(t *testing.T) {
	t.Parallel()
	dated := model.Skip{Rule: "go.a.1", In: []string{"a/b"}, Until: "2027-01-31"}
	named := model.Skip{Rule: "go.a.1", In: []string{"app/[id]"}}
	for name, c := range map[string]struct {
		skip              model.Skip
		rule, file, today string
		want              project.SkipMiss
	}{
		"on its last day":        {dated, "go.a.1", "a/b/c.go", "2027-01-31", ""},
		"the folder itself":      {dated, "go.a.1", "a/b", "2027-01-01", ""},
		"the day after":          {dated, "go.a.1", "a/b/c.go", "2027-02-01", project.SkipEnded},
		"no date":                {dated, "go.a.1", "a/b/c.go", "", project.SkipNoDay},
		"another rule":           {dated, "go.a.2", "a/b/c.go", "2027-01-01", project.SkipOtherRule},
		"a longer name":          {dated, "go.a.1", "a/bc.go", "2027-01-01", project.SkipOtherPath},
		"no file":                {dated, "go.a.1", "", "2027-01-01", project.SkipOtherPath},
		"whole project, no date": {model.Skip{Rule: "go.a.1"}, "go.a.1", "", "", ""},
		"brackets are a name":    {named, "go.a.1", "app/[id]/page.tsx", "", ""},
		"brackets are no class":  {named, "go.a.1", "app/i/page.tsx", "", project.SkipOtherPath},
	} {
		if got := project.SkipMisses(c.skip, model.RuleID(c.rule), c.file, c.today); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	skips := []model.Skip{dated, {Rule: "go.a.1", In: []string{"ci.yml"}, Until: "2027-01-31"}}
	if project.SkippedAt([]model.Skip{{Rule: "go.a.1", In: []string{"ci.yml"}}}, "go.a.1", "ci.yml", "2027-01-01") {
		t.Error("SkippedAt takes a line with no until")
	}
	if !project.SkippedAt(skips, "go.a.1", "ci.yml", "2027-01-01") || project.SkippedAt(skips, "go.a.1", "a/b/c.go", "2027-01-01") {
		t.Error("SkippedAt takes a file named in in, and no file under a folder")
	}
	if project.SkippedAt(skips, "go.a.2", "ci.yml", "2027-01-01") || project.SkippedAt([]model.Skip{{Rule: "go.a.1"}}, "go.a.1", "ci.yml", "2027-01-01") {
		t.Error("SkippedAt takes another rule's line, or one of the whole project")
	}
}
