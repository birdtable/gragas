package tags

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTagSuggestionsAreSaidByTheirFields: each field of the answer of bare tags
// is said once, and one with nothing to suggest is one line. A line that cannot
// be said is left off its row.
// Planted failure: a folder with a dependency is said by its file alone.
func TestTagSuggestionsAreSaidByTheirFields(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		found model.TagSuggestions
		want  []string
	}{
		"nothing": {model.TagSuggestions{}, []string{"the pin holds every tag the files show"}},
		"a note":  {model.TagSuggestions{Note: "no way to look"}, []string{"no way to look"}},
		"unread": {
			model.TagSuggestions{Unread: []model.UnreadFile{{Path: "go.mod", Why: "go.mod: cut short"}}},
			[]string{"no tag is suggested from what was read", "go.mod: cut short; no tag was looked for in it"},
		},
		"all": {
			model.TagSuggestions{
				Units: []model.UnitTags{{Dir: ".", Suggested: []model.SuggestedTag{
					{Tag: "language:x", File: "a.x", Rules: 0},
					{Tag: "kind:y", File: "m.json", Dependency: "lib", More: 2, Rules: 3, Add: "add it"},
				}}},
				Unseen:  []model.UnseenTag{{Tag: "kind:z", Remove: "remove it"}, {Tag: "kind:w"}},
				LeftOut: []string{"sub"},
			},
			[]string{
				"a tag is added to the pin for the whole project, not for one folder",
				"in the project's root:",
				"  language:x: seen in a.x; no rule would begin to apply",
				"  kind:y: seen in m.json (depends on lib) and 2 more; 3 rules would begin to apply: add it",
				"kind:z: chosen, no sign left: remove it",
				"kind:w: chosen, no sign left",
				"sub: a project with a pin of its own, left out here; in it, run gragas tags",
			},
		},
	} {
		if got := said(c.found); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
