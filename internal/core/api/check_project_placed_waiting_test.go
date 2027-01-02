package coreapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPlacedFileThatLacksAWaitingRuleEndsAsItsMarksSay: a must rule left out
// of a placed file for a place nobody named ends the run only where the
// release's marks show the project has what the place holds, and is said on one
// line else (docs/spec.md: "`check` is red over a waiting must rule only where
// the project shows it has the thing").
//
// Risk: every real project is red for good over things it does not have.
func TestAPlacedFileThatLacksAWaitingRuleEndsAsItsMarksSay(t *testing.T) {
	t.Parallel()
	one := oneStandinRule(t)
	for name, c := range map[string]struct {
		mark string
		word model.Word
		want string
	}{
		"nothing shows the thing": {`**/*.tsx`, model.Findings, "go.errors.1 is not judged: nothing shows that the project has views"},
		"a mark is there":         {`**/*.go`, model.NotReady, "go.errors.1 waits for views, and ui/a.go is there"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			bundle := func(book string) string {
				const was = `"key": "a", "target": "source", "severity": "error",`
				waits := strings.Replace(one(book), was, was+` "options": {"deny": [null]}, "fills": {"/deny/0": "views"}, "shown_by": [{"path": "`+c.mark+`"}],`, 1)
				// a second rule of the tool waits for nothing, so the tool stays
				// one a rule binds
				return withRule(t, waits, "go.errors.1", "go.errors.2", func(rule map[string]any) {
					binding := rule["bindings"].([]any)[0].(map[string]any)
					binding["key"] = "b"
					delete(binding, "options")
					delete(binding, "fills")
					delete(binding, "shown_by")
				})
			}
			got, _, err := placedProject{
				bundle:   bundle,
				files:    map[string]string{"ui/a.go": "package ui\n", "standin.yml": presetKeys},
				manifest: ownConfig(),
				install: runsBy(func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
						read, ok := bookIn(data)
						read.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
						return read, ok
					})
					w.Track(root, "ui/a.go")
					w.SeedRepo(root, porttest.Repo{Index: map[string]string{"ui/a.go": "package ui\n"},
						Bases: map[[2]string]string{{"origin/main", "HEAD"}: ""}})
					p := reads(w, root)
					p.Facts.Config = &plugin.ToolConfig{Files: []string{"standin.yml"}}
					return p
				}, "standin run"),
			}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := everythingSaid(got)
			naming := 0
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, "go.errors.1 is not judged") || strings.Contains(n.Msg, "leaves out go.errors.1") {
					naming++
				}
			}
			if got.Word() != c.word || !strings.Contains(said, c.want) || naming != 1 || got.NotJudged() != 1 {
				t.Errorf("ends %q with %d not judged and %d lines of the rule, want %q: %s", got.Word(), got.NotJudged(), naming, c.word, said)
			}
		})
	}
}

// withRule is the rulebook file book with a second rule, as, a copy of rule as
// change leaves it.
func withRule(t *testing.T, book, rule, as string, change func(rule map[string]any)) string {
	t.Helper()
	var read map[string]any
	if err := json.Unmarshal([]byte(book), &read); err != nil {
		t.Fatal(err)
	}
	in, _ := read["book"].(map[string]any)
	rules, _ := in["rules"].([]any)
	for _, r := range rules {
		if found, _ := r.(map[string]any); found["id"] == rule {
			data, err := json.Marshal(found)
			if err != nil {
				t.Fatal(err)
			}
			var second map[string]any
			if err := json.Unmarshal(data, &second); err != nil {
				t.Fatal(err)
			}
			second["id"] = as
			change(second)
			in["rules"] = append(rules, second)
			out, err := json.Marshal(read)
			if err != nil {
				t.Fatal(err)
			}
			return string(out)
		}
	}
	t.Fatalf("the bundle holds no rule %s", rule)
	return ""
}
