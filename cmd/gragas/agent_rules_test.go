package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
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
	p := testWorld(t, nil, config.Config{})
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

// TestARuleFileLeavesOutARuleAToolHoldsAndARuleOutsideTheProjectsTags: of three
// rules of the Go files, the file of their group holds the one no tool is
// proven to check. The one a proven binding holds is in no file, and the one a
// library alone is held to is in no file of a command line program; the same
// book gives it to a library, so it is the project's tags that leave it out.
func TestARuleFileLeavesOutARuleAToolHoldsAndARuleOutsideTheProjectsTags(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind string
		want []string
	}{
		{"cli", []string{"go.a.1"}},
		{"library", []string{"go.a.1", "go.a.3"}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()
			book := scopedBook()
			for i := range book {
				switch book[i].Name {
				case "scopes.jsonl":
					book[i].Data = append(book[i].Data, `{"scope_id":"go-library","description":"d"}`+"\n"...)
				case "scope_tags.jsonl":
					book[i].Data = append(book[i].Data, `{"scope_id":"go-library","tag_id":"language:go","is_excluded":false}`+"\n"+
						`{"scope_id":"go-library","tag_id":"kind:library","is_excluded":false}`+"\n"...)
				case "rules.jsonl":
					book[i].Data = append(book[i].Data, `{"rule_id":"go.a.1","statement":"one","strength":"must","status":"active","origin":"authored"}`+"\n"+
						`{"rule_id":"go.a.2","statement":"two","strength":"must","status":"active","origin":"authored"}`+"\n"+
						`{"rule_id":"go.a.3","statement":"three","strength":"must","status":"active","origin":"authored"}`+"\n"...)
				case "rule_scopes.jsonl":
					book[i].Data = append(book[i].Data, `{"rule_id":"go.a.1","scope_id":"go-files"}`+"\n"+
						`{"rule_id":"go.a.2","scope_id":"go-files"}`+"\n"+
						`{"rule_id":"go.a.3","scope_id":"go-library"}`+"\n"...)
				}
			}
			book = append(book,
				model.StoreFile{Name: "binding_proofs.jsonl", Data: []byte(`{"rule_id":"go.a.2","n":1}` + "\n")},
				rowsFile("tools", `{"tool_id":"lint","description":"d","hand_written_presets":false}`),
				rowsFile("bindings", `{"rule_id":"go.a.2","n":1,"tool_id":"lint","target":"go","entry":"two","severity":"error","rung":1,"run_point":"commit"}`))
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				".git/HEAD":             "ref: refs/heads/main\n",
				".gragas/pin.json":      `{"format":1,"rulebook":"fixture-base","source":"book","tags":["part:go","kind:` + tc.kind + `"]}` + "\n",
				"book/README.md":        "a rulebook\n",
				".gragas/manifest.json": `{"format":1,"kinds":["` + tc.kind + `"],"parts":["go"]}` + "\n",
				"go.mod":                "module example.com/a\n\ngo 1.27\n",
				"main.go":               "package main\n",
			})
			p := testWorld(t, nil, config.Config{})
			p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "book/README.md", "go.mod", "main.go"}}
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
			var held []string
			for _, f := range got {
				for line := range strings.SplitSeq(f.Text, "\n") {
					if id, _, found := strings.Cut(line, ": "); found && strings.HasPrefix(id, "go.a.") {
						held = append(held, id)
					}
				}
			}
			slices.Sort(held)
			if !slices.Equal(held, tc.want) {
				t.Errorf("the rule files hold %q of the three rules, want %q\n%q", held, tc.want, got)
			}
		})
	}
}
