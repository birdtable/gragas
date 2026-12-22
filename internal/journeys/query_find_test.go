package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// findProject is a committed project that pins a rulebook kept as tables, whose
// rules are filed under concerns that terms find. No statement says
// "integration", so its rules are found through the terms alone.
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
	rule := func(id, status, statement string) string {
		return `{"rule_id":"` + id + `","statement":"` + statement + `","strength":"must","status":"` + status + `","origin":"authored"}`
	}
	tag := func(name string) string {
		return `{"description":"d","dimension_id":"concern","tag_id":"go.` + name + `"}`
	}
	sourced := func(id string) string { return `{"rule_id":"` + id + `","source_id":"s1","backs":"statement","n":1}` }
	ids := []string{"go.auth.1", "go.auth.2", "go.auth.3", "go.auth.4", "go.calls.1", "go.ports.1"}
	var sources []string
	for _, id := range append(ids, "go.auth.9") {
		sources = append(sources, sourced(id))
	}
	for name, data := range map[string]string{
		// The rows of init's own tags are replaced, and its relation with them.
		"tag_relations.jsonl": lines(`{"related_tag_id":"base","relation":"implies","tag_id":"go"}`,
			`{"related_tag_id":"go","relation":"implies","tag_id":"go.auth"}`, `{"related_tag_id":"go","relation":"implies","tag_id":"go.outbound"}`,
			`{"related_tag_id":"go","relation":"implies","tag_id":"go.ports"}`),
		"tags.jsonl": lines(tag("auth"), tag("outbound"), tag("ports"),
			`{"description":"d","dimension_id":"part","tag_id":"go"}`, `{"description":"d","dimension_id":"layer","tag_id":"base"}`),
		"tag_terms.jsonl": lines(`{"tag_id":"go.auth","term":"auth"}`, `{"tag_id":"go.outbound","term":"integration"}`,
			`{"tag_id":"go.ports","term":"integration"}`),
		"rules.jsonl": lines(rule(ids[0], "active", "Check auth first."), rule(ids[1], "active", "Name the caller."),
			rule(ids[2], "active", "Log each auth refusal."), rule(ids[3], "active", "Expire auth sessions."),
			rule(ids[4], "active", "Set a deadline."), rule(ids[5], "active", "Keep adapters thin."),
			rule("go.auth.9", "proposed", "Auth integration, not yet in force.")),
		"rule_tags.jsonl": lines(`{"rule_id":"go.auth.1","tag_id":"go.auth"}`, `{"rule_id":"go.auth.2","tag_id":"go.auth"}`,
			`{"rule_id":"go.auth.2","tag_id":"go.outbound"}`, `{"rule_id":"go.calls.1","tag_id":"go.outbound"}`,
			`{"rule_id":"go.ports.1","tag_id":"go.ports"}`),
		"sources.jsonl":            lines(`{"source_id":"s1","kind":"guide","title":"t","locator":"https://example.test/guide"}`),
		"rule_sources.jsonl":       lines(sources...),
		"saved_queries.jsonl":      lines(`{"name":"of-strength","description":"d","sql":"SELECT rule_id FROM rules WHERE strength = $s ORDER BY 1"}`),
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
	commitAll(t, dir, env)
	return dir
}

// TestAProjectFindsItsRulesByWords: in a project, the built binary runs a saved
// query by its name. find answers the five rules in force that match the words
// best, finds a rule through a term of its concern, and runs the rulebook's own
// query with its value. A name that is not there, and find with no words, end
// usage and answer no row.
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

	got := first(queryJSON(t, dir, env, "", "find", "--param", "words=auth integration"))
	if len(got) != 5 || got[0] != "go.auth.2" || slices.Contains(got, "go.auth.9") {
		t.Errorf(`find "auth integration" = %q, want five rules in force with go.auth.2 first`, got)
	}
	got = first(queryJSON(t, dir, env, "", "find", "--param", "words=integration"))
	slices.Sort(got)
	if want := []string{"go.auth.2", "go.calls.1", "go.ports.1"}; !slices.Equal(got, want) {
		t.Errorf(`find "integration" = %q, want %q`, got, want)
	}
	if got := first(queryJSON(t, dir, env, "", "of-strength", "--param", "s=must")); len(got) != 7 {
		t.Errorf("the rulebook's own query = %q, want its seven rules", got)
	}
	for said, args := range map[string][]string{
		`did you mean "find"`: {"fnd"},
		"--param words=":      {"find"},
		"--param s=":          {"of-strength"},
	} {
		r := queryRun(t, dir, env, "", args...)
		if out := r.stdout + r.stderr; r.code != 2 || !strings.Contains(strings.Join(strings.Fields(out), " "), said) || strings.Contains(out, "go.auth") {
			t.Errorf("query %q: exit %d, want 2, %q and no row\n%s", args, r.code, said, out)
		}
	}
}
