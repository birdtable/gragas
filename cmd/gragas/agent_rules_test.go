package main

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestARuleFileIsAttachedByEveryPathTagOfItsScope: a scope holds when one of
// its path tags does, so a file is attached by the patterns of them all,
// however few files one has; a path tag the scope leaves out is named, since a
// pattern cannot leave files out.
func TestARuleFileIsAttachedByEveryPathTagOfItsScope(t *testing.T) {
	t.Parallel()
	book := scopedBook()
	for i := range book {
		switch book[i].Name {
		case "dimensions.jsonl":
			book[i].Data = append(book[i].Data, `{"description":"d","dimension_id":"role","when_missing":"nothing"}`+"\n"...)
		case "tags.jsonl":
			book[i].Data = append(book[i].Data, `{"description":"d","dimension_id":"role","tag_id":"role:docs"}`+"\n"+
				`{"description":"d","dimension_id":"role","tag_id":"role:test"}`+"\n"...)
		case "tag_matchers.jsonl":
			book[i].Data = append(book[i].Data, `{"matcher_kind":"path","name":null,"pattern":"**/*.md","tag_id":"role:docs"}`+"\n"+
				`{"matcher_kind":"path","name":null,"pattern":"**/*_test.go","tag_id":"role:test"}`+"\n"...)
		case "scopes.jsonl":
			book[i].Data = append(book[i].Data, `{"scope_id":"go-or-docs","description":"d"}`+"\n"+
				`{"scope_id":"go-not-tests","description":"d"}`+"\n"...)
		case "scope_tags.jsonl":
			book[i].Data = append(book[i].Data, `{"scope_id":"go-or-docs","tag_id":"language:go","is_excluded":false}`+"\n"+
				`{"scope_id":"go-or-docs","tag_id":"role:docs","is_excluded":false}`+"\n"+
				`{"scope_id":"go-not-tests","tag_id":"language:go","is_excluded":false}`+"\n"+
				`{"scope_id":"go-not-tests","tag_id":"role:test","is_excluded":true}`+"\n"...)
		case "rules.jsonl":
			book[i].Data = append(book[i].Data, `{"rule_id":"go.a.1","statement":"one","strength":"must","status":"active","origin":"authored"}`+"\n"+
				`{"rule_id":"go.a.2","statement":"two","strength":"must","status":"active","origin":"authored"}`+"\n"...)
		case "rule_scopes.jsonl":
			book[i].Data = append(book[i].Data, `{"rule_id":"go.a.1","scope_id":"go-or-docs"}`+"\n"+
				`{"rule_id":"go.a.2","scope_id":"go-not-tests"}`+"\n"...)
		}
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gragas/pin.json":      `{"format":1,"rulebook":"fixture-base","source":"book","tags":["part:go","kind:cli"]}` + "\n",
		"book/README.md":        "a rulebook\n",
		".gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"go.mod":                "module example.com/a\n\ngo 1.27\n",
		"main.go":               "package main\n",
		"main_test.go":          "package main\n",
	})
	p := shutWorld(t)
	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "book/README.md", "go.mod", "main.go", "main_test.go"}}
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	got, err := coreapi.AgentRules(t.Context(), p.Assets, rb, listHarness())
	if err != nil {
		t.Fatalf("AgentRules: %v", err)
	}
	var paths []string
	texts := map[string]string{}
	for _, f := range got {
		paths = append(paths, f.Path)
		texts[f.Path] = f.Text
	}
	const both, not = ".harness/rules-go-language-go+role-docs.md", ".harness/rules-go-language-go-not-role-test.md"
	want := []string{".harness/rules-go.md", ".harness/rules-go-language-go.md", not, both}
	if !slices.Equal(paths, want) {
		t.Fatalf("files = %q, want %q", paths, want)
	}
	for _, tc := range []struct{ file, has string }{
		{both, "globs:\n  - \"**/*.go\"\n  - \"**/*.md\"\n---\n"},
		{both, "\nFor files tagged language:go or role:docs. "},
		{not, "globs:\n  - \"**/*.go\"\n---\n"},
		{not, "\nFor files tagged language:go, but not files tagged role:test. "},
	} {
		if !strings.Contains(texts[tc.file], tc.has) {
			t.Errorf("%s = %q, want it to hold %q", tc.file, texts[tc.file], tc.has)
		}
	}
}
