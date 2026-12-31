package porttest_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheStandInHoldsAHistoryLineToTheRealSchema: a changed field with a dot is
// refused and one with a hyphen passes, a Plant still wins, and a schema that
// was not seeded says so. Risk: a command whose unit tests pass and whose line
// gragas's own schema refuses, so it fails only for a person who uses it.
func TestTheStandInHoldsAHistoryLineToTheRealSchema(t *testing.T) {
	t.Parallel()
	const name = "v3/history.schema.json"
	line := func(field string) []byte {
		return []byte(`{"format": 3, "number": 1, "kind": "base", "entity": "rulebook:fixture", "who": "a", ` +
			`"when": "2026-01-02T03:04:05Z", "plan": "sha256:` + strings.Repeat("a", 64) + `", ` +
			`"changed": [{"field": "` + field + `"}]}`)
	}
	w := porttest.NewWorld(t)
	schema := w.Ports().Schema
	said := func(doc []byte) string {
		t.Helper()
		got, err := schema.Check(name, doc, nil)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, p := range got {
			out = append(out, p.Msg)
		}
		return strings.Join(out, "; ")
	}
	if got := said(line("base-version")); !strings.Contains(got, "was not compiled") {
		t.Errorf("an unseeded schema says %q", got)
	}
	w.SeedSchemas(name)
	if got := said(line("base-version")); got != "" {
		t.Errorf("a good line is refused: %s", got)
	}
	if got := said(line("base.version")); !strings.Contains(got, "changed/0/field") || !strings.Contains(got, "does not match") {
		t.Errorf("a field with a dot says %q", got)
	}
	w.Plant(name, line("base.version"), model.Problem{Msg: "planted"})
	if got := said(line("base.version")); got != "planted" {
		t.Errorf("a planted line says %q", got)
	}
}

// TestARefusedLineIsSaidByAWordThatReadsTheSameWorld: the say of a command
// reads the names list through the world's Owned, at the first word of a
// refusal. Risk: the stand-in holds its own lock while it checks, so a wrong
// line in a run with a names list hangs the package and is no red.
func TestARefusedLineIsSaidByAWordThatReadsTheSameWorld(t *testing.T) {
	t.Parallel()
	const name = "v3/history.schema.json"
	w := porttest.NewWorld(t)
	w.SeedSchemas(name)
	p := w.Ports()
	read := false
	got, err := p.Schema.Check(name, []byte(`{"format": 3}`), func(word string) string {
		_, _ = p.Owned.ReadOwned("/names")
		read = true
		return word
	})
	if err != nil || len(got) == 0 || !read {
		t.Errorf("Check = %+v, %v, a word said %v; want a problem said through the world", got, err, read)
	}
}
