package publish

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// A tag's page shows its rules' statements, so it carries the credits of their
// sources, and a changed credit changes what the page was made from.
func TestATagPageCreditsTheSourcesOfTheRulesItShows(t *testing.T) {
	t.Parallel()
	rb := answers{rows: map[string]model.StoreRows{
		"FROM tags": table("tag_id description", "one;", "shared;", "plain;"),
		"FROM rule_tags": table("tag_id rule_id statement strength standing is_trial is_blocked is_unproven is_warns",
			"one;a.1;One.;MUST;enforced;false;false;false;false",
			"plain;a.4;Four.;MUST;enforced;false;false;false;false",
			"shared;a.1;One.;MUST;enforced;false;false;false;false",
			"shared;a.2;Two.;MUST;enforced;false;false;false;false",
			"shared;a.3;Three.;MUST;enforced;false;false;false;false"),
	}}
	pages := func(t *testing.T, credits map[string][]string) map[string]model.DocsPage {
		t.Helper()
		b := &docsBook{name: "book", language: "en", licence: "CC0-1.0", credits: credits}
		got, err := b.tagPages(t.Context(), rb)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]model.DocsPage{}
		for _, p := range got {
			out[p.Path] = p
		}
		return out
	}
	credits := map[string][]string{"a.1": {"Zed"}, "a.2": {"Ann"}, "a.3": {"Zed"}}
	first := pages(t, credits)
	for _, c := range []struct{ name, path, want string }{
		{"a credited rule's source is credited", "tags/one.md", "Zed"},
		{"each credit stands once, in order", "tags/shared.md", "Ann; Zed"},
		{"rules that credit nobody leave the rulebook's name", "tags/plain.md", "book"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := first[c.path].Rendering.Attribution
			if len(got) != 1 || got[0].Text != c.want {
				t.Errorf("%s is credited %v, want %q", c.path, got, c.want)
			}
		})
	}
	credits["a.2"] = []string{"Bea"}
	if after := pages(t, credits); string(after["tags/shared.md"].Source) == string(first["tags/shared.md"].Source) {
		t.Error("a changed credit left the page's source as it was")
	}
}
