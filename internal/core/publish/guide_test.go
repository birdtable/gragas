package publish

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// What a rulebook wrote in a section's body is on the page as text or code:
// nothing of it runs where the host builds the page or where it is read.
func TestASectionsBodyRunsNothing(t *testing.T) {
	t.Parallel()
	body := bodyWriter{own: map[string]bool{"limits": true}}
	for in, want := range map[string]string{
		"import x from \"y\"":                     "&#x69;mport x from \"y\"",
		"a\n\nexport const a = 1":                 "a\n\n&#x65;xport const a = 1",
		"- a\n\nimport \"x\"":                     "- a\n\n&#x69;mport \"x\"",
		"- a\nimport \"x\"":                       "- a\n  &#x69;mport \"x\"",
		"a\nim&#112;ort z":                        "a\n&#x69;mport z",
		"a&#10;export b":                          "a export b",
		"{process.exit()}":                        "&#x7b;process.exit()&#x7d;",
		"<script>alert(1)</script>":               "&#x3c;script\\>alert(1)&#x3c;/script\\>",
		"a <Tag on={1}/> b":                       "a &#x3c;Tag on=&#x7b;1&#x7d;/\\> b",
		"<div>\n\nexport const a":                 "&#x3c;div\\>\n\n&#x65;xport const a",
		"[go](javascript:alert(1))":               "go",
		"[go]( JAVA&#x53;cript:a)":                "go",
		"[go][r]\n\n[r]: javascript:alert(1)":     "go",
		"<javascript:alert(1)>":                   "javascript:alert(1)",
		"![x](data:text/html,a)":                  "x",
		"[a](../b.md?x=1&y=2)":                    "[a](../b.md?x=1&amp;y=2)",
		"[a](<b c{d}>)":                           "[a](b%20c%7Bd%7D)",
		"    {a}\n    <b>":                        "~~~\n{a}\n<b>\n~~~",
		"````\n```js\n{a}\n```\n````":             "~~~\n```js\n{a}\n```\n~~~",
		"~~~~\n~~~\n~~~~":                         "~~~~\n~~~\n~~~~",
		"```go\nfunc a() {}":                      "~~~go\nfunc a() {}\n~~~",
		"```mdx-code-block\n<A/>\n```":            "~~~\n<A/>\n~~~",
		"``a ` {b}``":                             "``a ` {b}``",
		"---\ntitle: x\n---":                      "***\n\n### title: x",
		"# Limits\n\n## Other":                    "**Limits**\n\n### Other",
		"## A {#limits}":                          "**A &#x7b;\\#limits&#x7d;**",
		"| a | b |\n|:--|--:|\n| `x\\|y` | <i> |": "| a | b |\n| :--- | ---: |\n| `x\\|y` | &#x3c;i\\> |",
		"> 1. *a*\n> 2. **b**":                    "> 1. *a*\n> 2. **b**",
	} {
		if got := body.write(in); got != want {
			t.Errorf("the body %q = %q, want %q", in, got, want)
		}
	}
}

func TestEqualHeadingsGetAnchorsOfTheirOwn(t *testing.T) {
	t.Parallel()
	taken := map[string]bool{}
	got := []string{anchorOf("A b", taken), anchorOf("A b", taken), anchorOf("A b", taken)}
	if want := []string{"a-b", "a-b-2", "a-b-3"}; !slices.Equal(got, want) {
		t.Errorf("anchors = %v, want %v", got, want)
	}
}

func TestAGuidePageCarriesTheBlocksOfItsRules(t *testing.T) {
	t.Parallel()
	b := &docsBook{name: "book", language: "en", licence: "CC0-1.0", profile: model.DocsProfile{
		Fields: []model.DocsField{{Name: "title", Place: model.DocsBody}},
	}}
	read := guideBooks{
		cites: map[string][]guideCite{"s": {
			{Rule: "a.1", Location: "Errors"}, {Rule: "a.1", Location: "errors"},
			{Rule: "a.2", Location: "errors"}, {Rule: "a.3", Location: "Errors"},
			{Rule: "a.4", Location: "gone"},
		}},
		rules: map[string]guideRule{
			"a.1": {Rule: "a.1", Statement: "One.", Strength: "MUST", Standing: docsStanding{Word: "enforced"}},
			"a.2": {Rule: "a.2", Statement: "Two.", Standing: docsStanding{Word: "retired"}},
			"a.3": {Rule: "a.3", Statement: "Old.", ReplacedBy: "a.1", Standing: docsStanding{Word: "retired"}},
			"a.4": {Rule: "a.4", Statement: "Four.", Standing: docsStanding{Word: "advisory"}},
		},
		credit: map[string]string{"s": "them"},
	}
	g := guide{ID: "g", Source: "s", Title: "Guide", Sections: []guideSection{{Heading: "Errors", Body: "Prose."}}}
	page, carried, err := b.guidePage(g, read)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Guide\n\n## Errors\n\nProse.\n"
	text := string(page.Data)
	if !strings.HasPrefix(text, want) || page.Path != "guides/g.md" {
		t.Errorf("%s = %q, want it to begin %q", page.Path, text, want)
	}
	if !slices.Equal(carried, []string{"a.1", "a.2", "a.3", "a.4"}) {
		t.Errorf("carried %v", carried)
	}
	after := strings.Index(text, "## "+uncited)
	if after < 0 || strings.Index(text, "a.4") < after || strings.Count(text, "- [a.1](../rules/a.1.md): One.\n") != 1 {
		t.Errorf("the page places its blocks wrongly:\n%s", text)
	}
	for _, id := range carried {
		block, err := ruleBlock(read.rules[id])
		if err != nil || !strings.Contains(text, block) {
			t.Errorf("the page lacks the block of %s, %q: %v", id, block, err)
		}
	}
	if old, _ := ruleBlock(read.rules["a.3"]); strings.Contains(old, "Old.") || !strings.Contains(old, "retired") {
		t.Errorf("a replaced rule's block = %q", old)
	}
}
