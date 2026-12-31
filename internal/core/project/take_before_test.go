package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestATakeOfAnOlderReleaseFollowsARuleToItsNewID: a take names a rule by the
// id the next release gives it. Over the older release it still takes the rule,
// in the folders the line names, and a line of a subject takes only what that
// release tags so. Risk: check reads the older release without a must rule the
// project took, or with one it did not.
func TestATakeOfAnOlderReleaseFollowsARuleToItsNewID(t *testing.T) {
	t.Parallel()
	wraps := []model.RuleTag{{Dimension: model.SubjectDimension, Tag: "subject.wraps"}}
	after := map[model.RuleID][]model.RuleID{"go.old": {"go.new"}}
	one := []string{"one"}
	before := []model.Rule{{ID: "go.old", Books: one}, {ID: "go.kept", Books: one}}
	now := []model.Rule{{ID: "go.new", Aliases: []model.RuleID{"go.old"}, Tags: wraps, Books: one}, {ID: "go.kept", Books: one}}
	for name, c := range map[string]struct {
		take []model.Take
		want []string
	}{
		"by its new id":    {[]model.Take{{Rule: "go.new", In: []string{"cmd"}}}, []string{"go.old cmd"}},
		"by a tag of now":  {[]model.Take{{Subject: "wraps"}, {Rule: "go.kept"}}, []string{"go.kept"}},
		"by another alone": {[]model.Take{{Rule: "go.kept"}}, []string{"go.kept"}},
	} {
		for books, pin := range map[string]model.Pin{
			"one rulebook":  {Rulebook: "one", Take: c.take},
			"two rulebooks": {Rulebook: "one", Take: c.take, More: []model.PinEntry{{Rulebook: "two"}}},
		} {
			var got []string
			for _, k := range project.TakeBefore(pin, before, now, after) {
				for _, r := range before {
					if !project.LineNames(r, k.Rule, k.Subject) {
						continue
					}
					line := string(r.ID)
					for _, in := range k.In {
						line += " " + in
					}
					got = append(got, line)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("%s, %s: taken of the older release: %q, want %q", name, books, got, c.want)
			}
		}
	}
	// the second's rule of one id becomes the first's: a line speaks for the
	// rules of its own entry's rulebook alone
	two := []string{"two"}
	shared := map[model.RuleID][]model.RuleID{"two:go.x": {"go.x"}}
	was := []model.Rule{{ID: "go.x", Books: one}, {ID: "two:go.x", Books: two}, {ID: "two:go.y", Books: two}}
	is := []model.Rule{{ID: "go.x", Books: []string{"one", "two"}}, {ID: "two:go.y", Books: two}}
	for name, c := range map[string]struct {
		take string
		want bool
	}{"the second takes another": {"go.y", false}, "the second takes it": {"go.x", true}} {
		pin := model.Pin{Rulebook: "one", More: []model.PinEntry{{Rulebook: "two", Take: []model.Take{{Rule: c.take}}}}}
		got := slices.ContainsFunc(project.TakeBefore(pin, was, is, shared), func(k model.Take) bool { return k.Rule == "two:go.x" })
		if got != c.want {
			t.Errorf("%s: a line takes two:go.x of the older release: %t, want %t", name, got, c.want)
		}
	}
}
