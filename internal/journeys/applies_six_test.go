package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sixProject is a project of the tags given over a book of two parts, with a
// rule of a kind and a rule a kind is exempt from.
func sixProject(t *testing.T, tags string) (dir string, env map[string]string) {
	t.Helper()
	env = ruleEnv(t)
	dir = newFolder(t)
	book := filepath.Join(dir, "book")
	if err := os.Mkdir(book, 0o750); err != nil {
		t.Fatal(err)
	}
	ends(t, "init of the book", initRun(t, book, "80", append(initFlags(), "--apply")...), 0, "done")
	lines := func(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
	rule := func(id, status, more string) string {
		return `{"id":"` + id + `","statement":"Hold ` + id + `.","strength":"must","status":"` + status + `","origin":"authored","sources":[{"ref":"s1","backs":"statement"}]` + more + `}`
	}
	put(t, dir, map[string]string{
		"book/tags.jsonl": lines(`{"description":"d","dimension_id":"kind","tag_id":"kind.service"}`, `{"description":"d","dimension_id":"kind","tag_id":"kind.library"}`,
			`{"description":"d","dimension_id":"part","tag_id":"go"}`, `{"description":"d","dimension_id":"part","tag_id":"web"}`, `{"description":"d","dimension_id":"layer","tag_id":"base"}`),
		"book/tag_relations.jsonl": lines(`{"related_tag_id":"base","relation":"implies","tag_id":"go"}`, `{"related_tag_id":"base","relation":"implies","tag_id":"web"}`),
		"book/sources.jsonl":       lines(`{"source_id":"s1","kind":"guide","title":"t","locator":"https://example.test/guide"}`),
		"book/scopes.jsonl":        lines(`{"description":"a service","scope_id":"service"}`, `{"description":"a library","scope_id":"library"}`),
		"book/scope_tags.jsonl":    lines(`{"is_excluded":false,"scope_id":"service","tag_id":"kind.service"}`, `{"is_excluded":false,"scope_id":"library","tag_id":"kind.library"}`),
		".gragas/pin.json":         onePin(`"name":"demo","source":"book"`, tags),
		"x.go":                     "package x\n",
		"page.html":                "<p></p>\n",
	})
	put(t, filepath.Join(dir, "book"), ruleFiles(t, "base",
		rule("go.errors.1", "active", `,"scopes":["service"]`),
		rule("go.errors.2", "proposed", ""),
		rule("go.errors.3", "trial", ""),
		rule("go.layout.1", "active", `,"exemptions":[{"scope":"library","reason":"It has no main package."}]`),
		rule("go.layout.2", "active", ""),
		rule("web.forms.1", "active", "")))
	return dir, env
}

// TestSixProjectsAreAskedTheSameRules: query names the rules status names, in
// six projects, one of them with no kind, and counts the proposed ones it does
// not show. The book is read by the real store, which the package of the other
// six-project test stands in for.
// Planted failure: a query that decides it its own way.
func TestSixProjectsAreAskedTheSameRules(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, tags string
		rules      []string // what status names, the proposed one aside
	}{
		{"a service", `"kind:service","part:go"`, []string{"go.errors.1", "go.errors.3", "go.layout.1", "go.layout.2"}},
		{"a library", `"kind:library","part:go"`, []string{"go.errors.3", "go.layout.2"}},
		// a rule that a kind is exempt from is undecided where no kind is named
		{"no kind", `"part:go"`, []string{"go.errors.3", "go.layout.2"}},
		{"two kinds", `"kind:library","kind:service","part:go"`, []string{"go.errors.1", "go.errors.3", "go.layout.1", "go.layout.2"}},
		{"a web page", `"kind:service","part:web"`, []string{"web.forms.1"}},
		{"two parts", `"kind:library","part:go","part:web"`, []string{"go.errors.3", "go.layout.2", "web.forms.1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir, env := sixProject(t, c.tags)

			var status struct {
				Standings []struct {
					Standing string
					Rules    []struct{ ID string }
				}
			}
			r := run(t, dir, env, "status", "--json")
			if err := json.Unmarshal([]byte(r.stdout), &status); err != nil || r.code != 0 {
				t.Fatalf("status: exit %d, %v\n%s%s", r.code, err, r.stdout, r.stderr)
			}
			var named []string
			proposed := 0
			for _, s := range status.Standings {
				for _, rule := range s.Rules {
					if s.Standing == "proposed" {
						proposed++
					} else {
						named = append(named, rule.ID)
					}
				}
			}
			slices.Sort(named)
			if !slices.Equal(named, c.rules) {
				t.Fatalf("status names %v, want %v", named, c.rules)
			}

			// a file is answered the rules of its part, so the two files
			// together are asked what the project is
			var asked []string
			hidden := map[string]int{}
			for _, file := range []string{"x.go", "page.html"} {
				var doc struct {
					Rules struct {
						Groups   map[string]struct{ Rules []struct{ ID string } }
						Proposed int `json:"proposed_not_shown"`
					}
				}
				q := run(t, dir, env, "query", "--file", file, "--json")
				if err := json.Unmarshal([]byte(q.stdout), &doc); err != nil || q.code != 0 {
					t.Fatalf("query --file %s: exit %d, %v\n%s%s", file, q.code, err, q.stdout, q.stderr)
				}
				for _, g := range doc.Rules.Groups {
					for _, rule := range g.Rules {
						asked = append(asked, rule.ID)
					}
				}
				hidden[file] = doc.Rules.Proposed
			}
			slices.Sort(asked)
			if asked = slices.Compact(asked); !slices.Equal(asked, named) {
				t.Errorf("query names %v, status %v", asked, named)
			}
			if got := max(hidden["x.go"], hidden["page.html"]); got != proposed {
				t.Errorf("query counts %v proposed rules it does not show, status names %d", hidden, proposed)
			}
		})
	}
}
