package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// Risk: the agent files are written from the pin as it is, name a rule the pin
// the same plan writes leaves out, and the next check calls them stale.
func TestTheSkipsAnsweredForAreLeftOutOfTheAgentFilesBuild(t *testing.T) {
	t.Parallel()
	const rule = "std.errors.1"
	answers := func(pin string, added []model.Skip) string {
		t.Helper()
		u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", files: map[string]string{pinFile: pin, "go.mod": "module demo\n\ngo 1.26\n", "a.go": "package demo\n"}}
		w := upWorld(t, u)
		w.SeedRepo(rootOf(t, w), porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Files: u.files}}})
		fetchedInto(t, w, porttest.TreeSum(u.release(t, "1.0.0")))
		// the fake answers these of no book
		seed := porttest.StoreSeed{Selects: map[string]model.StoreRows{}}
		for _, q := range []string{
			"SELECT matcher_id, tag_id, matcher_kind, pattern, name FROM tag_matchers ORDER BY matcher_id",
			"SELECT dimension_id, when_missing FROM dimensions ORDER BY dimension_id",
			"SELECT dimension_id, tag_id FROM tags ORDER BY tag_id",
			"SELECT other_rulebook FROM rulebook_extends UNION ALL SELECT other_rulebook FROM rulebook_imports ORDER BY 1",
		} {
			seed.Selects[q] = model.StoreRows{}
		}
		w.SeedStore(seed)
		book := []model.StoreFile{{Name: format.RulebookFile, Data: []byte(u.release(t, "1.0.0")[format.RulebookFile])}}
		if err := coreapi.AgentsBuiltWith(t.Context(), w.Ports(), upRepo, book, added); err != nil {
			t.Fatal(err)
		}
		loads := w.StoreLoaded()
		for _, f := range loads[len(loads)-1].Files {
			if f.Name == "rule_answers.jsonl" {
				return string(f.Data)
			}
		}
		t.Fatal("no answers were loaded")
		return ""
	}
	base := strings.Replace(upPin("1.0.0"), "part:base", "part:std", 1)
	skipped := strings.Replace(base, "{", `{"skip":[{"rule":"`+rule+`"}],`, 1)
	asked, written := answers(base, []model.Skip{{Rule: rule}}), answers(skipped, nil)
	if asked != written || asked == answers(base, nil) {
		t.Errorf("the files are built from\n%s\nand a check of the written pin judges\n%s", asked, written)
	}
}
