package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// findProject is a committed project that pins a rulebook kept as tables, whose
// rules are filed under concerns.
func findProject(t *testing.T, env map[string]string) string {
	t.Helper()
	dir := newFolder(t)
	book := filepath.Join(dir, "book")
	if err := os.Mkdir(book, 0o750); err != nil {
		t.Fatal(err)
	}
	if r := initRun(t, book, "80", append(initFlags(), "--apply")...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	lines := func(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
	// each rule cites the one source; tags are those it is filed under
	rule := func(id, status, statement string, tags ...string) string {
		filed := ""
		if len(tags) > 0 {
			filed = `,"tags":["` + strings.Join(tags, `","`) + `"]`
		}
		return `{"id":"` + id + `","statement":"` + statement + `","strength":"must","status":"` + status +
			`","origin":"authored","sources":[{"ref":"s1","backs":"statement"}]` + filed + `}`
	}
	tag := func(name string) string {
		return `{"description":"d","dimension_id":"concern","tag_id":"go.` + name + `"}`
	}
	for name, data := range map[string]string{
		// The rows of init's own tags are replaced, and its relation with them.
		"tag_relations.jsonl": lines(`{"related_tag_id":"base","relation":"implies","tag_id":"go"}`,
			`{"related_tag_id":"go","relation":"implies","tag_id":"go.auth"}`, `{"related_tag_id":"go","relation":"implies","tag_id":"go.outbound"}`,
			`{"related_tag_id":"go","relation":"implies","tag_id":"go.ports"}`),
		"tags.jsonl": lines(tag("auth"), tag("outbound"), tag("ports"),
			`{"description":"d","dimension_id":"part","tag_id":"go"}`, `{"description":"d","dimension_id":"layer","tag_id":"base"}`),
		"sources.jsonl":            lines(`{"source_id":"s1","kind":"guide","title":"t","locator":"https://example.test/guide"}`),
		"../.gragas/pin.json":      `{"format":1,"rulebook":"demo","source":"book","tags":["part:go"]}` + "\n",
		"../.gragas/manifest.json": `{"format":1,"parts":["go"]}` + "\n",
	} {
		p := filepath.Join(book, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(t, book, ruleFiles(t, "base",
		rule("go.auth.1", "active", "Check auth first.", "go.auth"),
		rule("go.auth.2", "active", "Name the caller.", "go.auth", "go.outbound"),
		rule("go.auth.3", "active", "Log each auth refusal."),
		rule("go.auth.4", "active", "Expire auth sessions."),
		rule("go.calls.1", "active", "Set a deadline.", "go.outbound"),
		rule("go.ports.1", "active", "Keep adapters thin.", "go.ports"),
		rule("go.auth.9", "proposed", "Auth integration, not yet in force.")))
	commitAll(t, dir, env)
	return dir
}

// TestAProjectFindsItsRulesByWords: in a project, the built binary runs a saved
// query by its name. find answers the five rules in force that match the words
// best. A name that is not there, and find with no words, end usage and answer
// no row.
// Risk: a task that asks about a subject is told no rule, or a name typed wrong
// is read as an answer.
func TestAProjectFindsItsRulesByWords(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := findProject(t, env)
	first := func(doc queryDoc) []string {
		var out []string
		for _, r := range doc.Rows {
			id, _ := r[0].(string)
			out = append(out, id)
		}
		return out
	}

	got := first(queryJSON(t, dir, env, "", "find", "--param", "words=auth deadline"))
	slices.Sort(got)
	if want := []string{"go.auth.1", "go.auth.2", "go.auth.3", "go.auth.4", "go.calls.1"}; !slices.Equal(got, want) {
		t.Errorf(`find "auth deadline" = %q, want the five rules in force %q`, got, want)
	}
	for said, args := range map[string][]string{
		`did you mean "find"`: {"fnd"},
		"--param words=":      {"find"},
	} {
		r := queryRun(t, dir, env, "", args...)
		if out := r.stdout + r.stderr; r.code != 2 || !strings.Contains(strings.Join(strings.Fields(out), " "), said) || strings.Contains(out, "go.auth") {
			t.Errorf("query %q: exit %d, want 2, %q and no row\n%s", args, r.code, said, out)
		}
	}
}
