package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestBareTagsSuggestsWhatTheFilesShow: a file that shows a tag the pin does
// not hold is said with the rules that would begin, check names the same tag,
// after the line it gives the rules apply to the file and the suggestion is
// gone, and a tag that nothing shows any more is named. A project of its own
// below is left out, and nothing is written by the bare command.
// Planted failure: a tag the pin holds is suggested again.
func TestBareTagsSuggestsWhatTheFilesShow(t *testing.T) {
	t.Parallel()
	const before = `{"format":1,"rulebooks":[{"name":"my-rules","source":"book"}],"tags":["part:base"]}` + "\n"
	cfg, dir := languageProject(t, before)
	book := filepath.Join(dir, "book")
	writeIn(t, book, "tag_matchers.jsonl", `{"matcher_kind":"file_present","pattern":"**/go.mod","tag_id":"language.go"}`+"\n")
	writeIn(t, dir, "svc/go.mod", "module example.com/svc\n")
	writeIn(t, dir, "other/go.mod", "module example.com/other\n")
	writeIn(t, dir, "other/.gragas/pin.json", before)
	commit := func(words ...[]string) {
		t.Helper()
		for _, args := range words {
			configtest.MustGit(t, dir, nil, args...)
		}
	}
	commit([]string{"init", "-q"}, []string{"config", "user.email", "a@example.com"}, []string{"config", "user.name", "a"}, []string{"add", "-A"}, []string{"commit", "-qm", "start"})
	run := func(says []string, never string, args ...string) {
		t.Helper()
		got, said := gragasIn(t.Context(), t, cfg, dir, args...)
		if got != 0 {
			t.Errorf("gragas %v: exit %d, want 0\n%s", args, got, said)
		}
		for _, want := range says {
			if !strings.Contains(said, want) {
				t.Errorf("gragas %v does not say %q:\n%s", args, want, said)
			}
		}
		if never != "" && strings.Contains(said, never) {
			t.Errorf("gragas %v says %q:\n%s", args, never, said)
		}
	}
	run([]string{"language:go: seen in svc/go.mod; 1 rule would begin to apply", "gragas tags add language:go --apply", "for the whole project", "other: a project with a pin of its own"}, "other/go.mod", "tags")
	if b, err := os.ReadFile(filepath.Join(dir, ".gragas", "pin.json")); err != nil || string(b) != before {
		t.Errorf("bare tags wrote the pin: %q, %v", b, err)
	}
	if _, said := gragasIn(t.Context(), t, cfg, dir, "check"); !strings.Contains(said, "language:go: seen in") {
		t.Errorf("check does not name the tag bare tags names:\n%s", said)
	}
	const line = "1 rule for language:go exists, language:go isn't chosen here"
	run([]string{line}, "", "query", "--file", "svc/main.go")
	run(nil, line, "query", "--file", "readme.md")
	run([]string{`"dir": "."`, `"file": "svc/go.mod"`, `"tag": "language:go"`, `"add": "gragas tags add language:go --apply"`, `"unread": []`, `"unseen": []`, `"other"`}, "", "tags", "--json")
	run(nil, "", "tags", "add", "language:go", "--apply")
	run([]string{"base.general.1"}, line, "query", "--file", "svc/main.go")
	run([]string{"the pin holds every tag the files show"}, "would begin", "tags")
	run([]string{`"signs": 1`, `"units": []`, `"unseen": []`, `"unread": []`}, "", "tags", "--json")
	commit([]string{"rm", "-rqf", "svc", "other"})
	run([]string{"language:go: chosen, no sign left: gragas tags remove language:go"}, "would begin", "tags")
	// what was not read may show the tag, so none is named as without a sign
	writeIn(t, dir, "package.json", "{")
	commit([]string{"add", "package.json"})
	run([]string{`"path": "package.json"`, `"unseen": []`}, "", "tags", "--json")
	run(nil, "no sign left", "tags")
}

// TestBareTagsSuggestsAFrameworkOnePageShows: beside a language the pin has
// chosen, one Astro page suggests its framework with the page and the rules
// that would begin; query says so on the page; after the line it gives both
// rules apply to the page and to no TypeScript file, and nothing is suggested.
// Planted failure: with no sign for the framework nothing is suggested.
func TestBareTagsSuggestsAFrameworkOnePageShows(t *testing.T) {
	t.Parallel()
	const pin = `{"format":1,"rulebooks":[{"name":"my-rules","source":"book"}],"tags":["part:base","language:typescript"]}` + "\n"
	cfg, dir := languageProject(t, pin)
	book := filepath.Join(dir, "book")
	add := func(table string, rows ...string) {
		t.Helper()
		was, _ := os.ReadFile(filepath.Join(book, table))
		writeIn(t, book, table, string(was)+strings.Join(rows, "\n")+"\n")
	}
	for _, d := range []string{"framework", "path"} {
		add("dimensions.jsonl", `{"description":"d","dimension_id":"`+d+`","when_missing":"nothing"}`)
	}
	add("tags.jsonl",
		`{"description":"d","dimension_id":"language","tag_id":"language.typescript"}`,
		`{"description":"d","dimension_id":"framework","tag_id":"framework.astro"}`,
		`{"description":"d","dimension_id":"path","tag_id":"path.astro"}`)
	add("tag_matchers.jsonl",
		`{"matcher_kind":"file_present","pattern":"**/*.astro","tag_id":"framework.astro"}`,
		`{"matcher_kind":"path","pattern":"**/*.astro","tag_id":"path.astro"}`)
	add("scopes.jsonl", `{"description":"d","scope_id":"astro-pages"}`)
	add("scope_tags.jsonl",
		`{"is_excluded":false,"scope_id":"astro-pages","tag_id":"framework.astro"}`,
		`{"is_excluded":false,"scope_id":"astro-pages","tag_id":"path.astro"}`)
	rules := []string{"base.general.2", "base.general.3"}
	var rows, scoped []string
	for _, id := range append([]string{"base.general.1"}, rules...) {
		rows = append(rows, `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"`+id+`","statement":"Say why.","status":"active","strength":"must"}`)
	}
	for _, id := range rules {
		scoped = append(scoped, `{"rule_id":"`+id+`","scope_id":"astro-pages"}`)
	}
	writeIn(t, book, "rules.jsonl", strings.Join(rows, "\n")+"\n")
	add("rule_scopes.jsonl", scoped...)
	writeIn(t, dir, "src/pages/index.astro", "<h1>Home</h1>\n")
	writeIn(t, dir, "src/main.ts", "export {}\n")
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"add", "-A"}, {"commit", "-qm", "start"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	run := func(says, never []string, args ...string) {
		t.Helper()
		got, said := gragasIn(t.Context(), t, cfg, dir, args...)
		if got != 0 {
			t.Errorf("gragas %v: exit %d, want 0\n%s", args, got, said)
		}
		for _, want := range says {
			if !strings.Contains(said, want) {
				t.Errorf("gragas %v does not say %q:\n%s", args, want, said)
			}
		}
		for _, not := range never {
			if strings.Contains(said, not) {
				t.Errorf("gragas %v says %q:\n%s", args, not, said)
			}
		}
	}
	const line = "2 rules for framework:astro exist, framework:astro isn't chosen here"
	run([]string{"framework:astro: seen in src/pages/index.astro; 2 rules would begin to apply", "gragas tags add framework:astro --apply"}, nil, "tags")
	run([]string{line}, rules, "query", "--file", "src/pages/index.astro")
	run(nil, nil, "tags", "add", "framework:astro", "--apply")
	run(rules, []string{line}, "query", "--file", "src/pages/index.astro")
	run(nil, rules, "query", "--file", "src/main.ts")
	run([]string{"the pin holds every tag the files show"}, []string{"would begin"}, "tags")
}

// TestBareTagsSeesADependencyAndASignAsWritten: a rulebook with no sign says
// so in the document; a sign with no folder in it is that file in any folder,
// for bare tags as for query; and a dependency a manifest names shows its tag
// to both.
// Planted failure: query matches a sign against the whole path alone.
func TestBareTagsSeesADependencyAndASignAsWritten(t *testing.T) {
	t.Parallel()
	cfg, dir := languageProject(t, `{"format":1,"rulebooks":[{"name":"my-rules","source":"book"}],"tags":["part:base"]}`+"\n")
	writeIn(t, dir, "svc/go.mod", "module example.com/svc\n\nrequire example.com/dep v1.0.0\n")
	writeIn(t, dir, "svc/x.json", "{}\n")
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"add", "-A"}, {"commit", "-qm", "start"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	run := func(says []string, never string, args ...string) {
		t.Helper()
		got, said := gragasIn(t.Context(), t, cfg, dir, args...)
		if got != 0 {
			t.Errorf("gragas %v: exit %d, want 0\n%s", args, got, said)
		}
		for _, want := range says {
			if !strings.Contains(said, want) {
				t.Errorf("gragas %v does not say %q:\n%s", args, want, said)
			}
		}
		if never != "" && strings.Contains(said, never) {
			t.Errorf("gragas %v says %q:\n%s", args, never, said)
		}
	}
	matchers := filepath.Join(dir, "book", "tag_matchers.jsonl")
	const line = "language:go isn't chosen here"

	run([]string{`"signs": 0`, `"units": []`, `"unseen": []`}, "", "tags", "--json")

	writeIn(t, filepath.Dir(matchers), "tag_matchers.jsonl", `{"matcher_kind":"file_present","pattern":"x.json","tag_id":"language.go"}`+"\n")
	run([]string{`"signs": 1`, `"file": "svc/x.json"`}, "", "tags", "--json")
	run([]string{line}, "", "query", "--file", "svc/x.json")

	writeIn(t, filepath.Dir(matchers), "tag_matchers.jsonl", `{"matcher_kind":"dependency","name":"example.com/dep","pattern":null,"tag_id":"language.go"}`+"\n")
	run([]string{`"dependency": "example.com/dep"`, `"file": "svc/go.mod"`}, "", "tags", "--json")
	run([]string{line}, "", "query", "--file", "svc/main.go")
}
