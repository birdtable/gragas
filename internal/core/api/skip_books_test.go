package coreapi_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestANewIDInOneRulebookNeverChangesWhatAnOldSkipMeans: a rulebook that gains
// an id another already has leaves each old line on the rule it named. A rule
// the first gains unchanged from the second is written the first's way, and the
// old line names none and is told so. Risk: a skip written for one rulebook's
// rule silences another's after a release.
func TestANewIDInOneRulebookNeverChangesWhatAnOldSkipMeans(t *testing.T) {
	t.Parallel()
	rule := func(id, statement string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Statement: statement}
	}
	join := func(first, second []model.Rule) []model.Rule {
		t.Helper()
		b, err := link.Join([]link.NamedBook{
			{Name: "first", Book: model.Book{Rules: first}},
			{Name: "second", Book: model.Book{Rules: second}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return b.Rules
	}
	// what each line silences, by the rules' statements
	silences := func(rules []model.Rule, lines ...string) map[string][]string {
		out := map[string][]string{}
		for _, line := range lines {
			for _, r := range rules {
				if project.SkipMisses(model.Skip{Rule: line}, r.ID, "a.go", "2026-01-01") == "" {
					out[line] = append(out[line], r.Statement)
				}
			}
		}
		return out
	}
	first := []model.Rule{rule("go.x.1", "one of the first")}
	second := []model.Rule{rule("go.x.1", "one of the second"), rule("go.x.7", "seven of the second")}
	lines := []string{"go.x.1", "second:go.x.1", "second:go.x.7"}
	before := silences(join(first, second), lines...)
	if len(before) != len(lines) {
		t.Fatalf("a line silences nothing: %v", before)
	}
	after := silences(join(
		append(first, rule("go.x.7", "seven of the first")),
		append(second, rule("go.x.2", "two of the second")),
	), lines...)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("the lines silenced %v and now %v", before, after)
	}
	shared := join(append(first, second[1]), second)
	if got := silences(shared, "second:go.x.7"); len(got) != 0 {
		t.Errorf("the old line of a rule now shared silences %v", got)
	}
	if got := project.OtherForm(shared, "second:go.x.7"); got != "go.x.7" {
		t.Errorf("the old line of a rule now shared is told %q", got)
	}
	for typed, want := range map[string]string{"go.x.7": "second:go.x.7", "first:go.x.1": "go.x.1"} {
		_, err := project.Waive(nil, model.WaiveRule{Rule: typed, Reason: "r", Owner: "o", Expiry: "2026-02-01", Path: "."}, join(first, second), "2026-01-01")
		if err == nil || !strings.Contains(err.Error(), "writes "+typed+" as "+want) {
			t.Errorf("a waiver of %s is answered %v", typed, err)
		}
	}
}
