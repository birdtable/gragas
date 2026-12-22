package main

import (
	"io"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// findBook is scopedBook with rules filed under concerns that terms find: no
// statement says "integration", so a search finds it through the term alone.
// Its last two rules say the words and do not apply: one is only proposed, one
// is of a part the project does not have.
func findBook() []model.StoreFile {
	book := scopedBook()
	for i := range book {
		switch book[i].Name {
		case "dimensions.jsonl":
			book[i].Data = append(book[i].Data, `{"description":"d","dimension_id":"concern","when_missing":"nothing"}`+"\n"...)
		case "tags.jsonl":
			for _, tag := range []string{"auth", "outbound", "ports"} {
				book[i].Data = append(book[i].Data, `{"description":"d","dimension_id":"concern","tag_id":"concern:`+tag+`"}`+"\n"...)
			}
		case "rules.jsonl":
			for _, r := range [][3]string{
				{"go.auth.1", "active", "check who calls before answering"},
				{"go.auth.2", "active", "sign what a service sends another"},
				{"go.auth.3", "trial", "keep auth out of handlers"},
				{"go.auth.4", "active", "auth tokens expire"},
				{"go.calls.1", "active", "give every outbound call a deadline"},
				{"go.ports.1", "active", "reach a database behind a port"},
				{"go.auth.9", "proposed", "auth integration"},
				{"py.auth.1", "active", "auth integration"},
			} {
				book[i].Data = append(book[i].Data, `{"rule_id":"`+r[0]+`","statement":"`+r[2]+`","strength":"must","status":"`+r[1]+`","origin":"authored"}`+"\n"...)
			}
		}
	}
	return append(book,
		rowsFile("rule_tags",
			`{"rule_id":"go.auth.1","tag_id":"concern:auth"}`,
			`{"rule_id":"go.auth.2","tag_id":"concern:auth"}`,
			`{"rule_id":"go.auth.2","tag_id":"concern:outbound"}`,
			`{"rule_id":"go.calls.1","tag_id":"concern:outbound"}`,
			`{"rule_id":"go.ports.1","tag_id":"concern:ports"}`),
		rowsFile("tag_terms",
			`{"tag_id":"concern:auth","term":"auth"}`,
			`{"tag_id":"concern:outbound","term":"integration"}`,
			`{"tag_id":"concern:ports","term":"integration"}`))
}

// TestFindAnswersTheFiveRulesHereThatMatchTheWordsBest: a term of a rule's
// concern finds it, the rule that holds both words is first, five answer and no
// more, and a rule that does not apply here is none of them.
// Risk: the ranking takes its five before the rules that do not apply are left
// out, so fewer answer than match.
func TestFindAnswersTheFiveRulesHereThatMatchTheWordsBest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gragas/pin.json":      `{"format":1,"rulebook":"fixture-base","source":"book","tags":["part:go","kind:cli"]}` + "\n",
		"book/README.md":        "a rulebook\n",
		".gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"go.mod":                "module example.com/a\n\ngo 1.27\n",
		"main.go":               "package main\n",
	})
	// The Tree is closed before dir is removed: Windows refuses to remove a
	// folder that is held open.
	p := worldOver(newTree(t), nil, config.Config{})
	t.Cleanup(func() {
		if err := p.Store.(io.Closer).Close(); err != nil {
			t.Error(err)
		}
	})
	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "book/README.md", "go.mod", "main.go"}}
	book := findBook()
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	find := func(words string) []string {
		t.Helper()
		got, err := coreapi.RunSaved(t.Context(), p.Assets, rb, book, "find", words)
		if err != nil {
			t.Fatalf("find %q: %v", words, err)
		}
		if err := got.Check(); err != nil {
			t.Fatalf("find %q: %v", words, err)
		}
		if want := []string{"rule_id", "statement", "score"}; !slices.Equal(got.Columns, want) {
			t.Fatalf("find %q answers the columns %q, want %q", words, got.Columns, want)
		}
		var ids []string
		for _, r := range got.Rows {
			id, ok := r[0].(string)
			if !ok {
				t.Fatalf("find %q: a rule is %T", words, r[0])
			}
			ids = append(ids, id)
		}
		return ids
	}

	// Six rules that apply hold one of the words.
	both := find("Auth, integration?")
	if len(both) != 5 || both[0] != "go.auth.2" {
		t.Errorf("find auth integration = %q, want five, go.auth.2 first", both)
	}
	for _, id := range both {
		if id == "go.auth.9" || id == "py.auth.1" {
			t.Errorf("find auth integration answers %s, which does not apply here", id)
		}
	}
	got := find("integration")
	slices.Sort(got)
	if want := []string{"go.auth.2", "go.calls.1", "go.ports.1"}; !slices.Equal(got, want) {
		t.Errorf("find integration = %q, want the ports and outbound-call rules %q", got, want)
	}
	if none := find("nothing-says-this"); len(none) != 0 {
		t.Errorf("find of a word no rule holds = %q", none)
	}
}
