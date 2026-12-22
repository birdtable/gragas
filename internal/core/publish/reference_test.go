package publish

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestATermIsUsedAsTheExplorerSays: the cases are the explorer's too.
func TestATermIsUsedAsTheExplorerSays(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../../explorer/contract/testdata/term-uses.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Case, Slug, Text string
		Used             bool
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("%d cases, %v", len(cases), err)
	}
	for _, c := range cases {
		if got := termUsed(termWords(c.Slug), c.Text); got != c.Used {
			t.Errorf("%s: %q in %q = %v, want %v", c.Case, c.Slug, c.Text, got, c.Used)
		}
	}
}

// TestAReferencePageKeepsItsTextAsText: a title, a definition and a locator
// with marks in them add no heading, link or line of their own.
func TestAReferencePageKeepsItsTextAsText(t *testing.T) {
	t.Parallel()
	b := &docsBook{name: "book", language: "en", licence: "CC0-1.0", profile: model.DocsProfile{
		Fields: []model.DocsField{{Name: "title", Place: model.DocsBody}},
	}}
	page, err := b.sourcePage(model.Source{
		Slug: "spec", Title: "A\n# B", Locator: "[x](y) https://a.example www.b.example", Attribution: "<i>",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "# A \\# B\n\n- Where: \\[x\\](y) https&#x3a;//a.example www&#x2e;b.example\n- Attribution: \\<i\\>\n\n## Rules that cite it\n\nNo rule cites this source.\n"
	if string(page.Data) != want || page.Path != "sources/spec.md" {
		t.Errorf("%s = %q, want %q", page.Path, page.Data, want)
	}
	page, err = b.decisionPage(model.Decision{Slug: "d", Title: "T", Supersedes: "../up"}, []string{"go.errors.1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"](../decisions/x__2e._2fup.md)", "](../rules/go.errors.1.md)"} {
		if !strings.Contains(string(page.Data), link) {
			t.Errorf("the decision's page lacks %q:\n%s", link, page.Data)
		}
	}
}
