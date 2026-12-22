package publish

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARulesExamplesAreNumberedAndAReplacedRuleShowsNone: two pairs are told
// apart, a pair that cannot be shown is said to be, and a replaced rule's page and
// its source leave its explanation out.
func TestARulesExamplesAreNumberedAndAReplacedRuleShowsNone(t *testing.T) {
	t.Parallel()
	b := &docsBook{name: "book", language: "en", licence: "CC0-1.0"}
	here := model.RulePair{Good: model.PairText{File: "good.go", Text: "good()\n"}, Bad: model.PairText{File: "bad.go", Text: "bad()\n"}}
	src := ruleSource{Rule: "go.errors.1", Why: ruleReason{definition: "Because."}, Pairs: []model.RulePair{here, {Good: model.PairText{Text: "pair 2 is not shown: <gone>"}}}}
	page, err := b.rulePage(src)
	if err != nil {
		t.Fatal(err)
	}
	want := "\n## Examples\n\n### Example 1\n\nBad:\n\n~~~go\nbad()\n~~~\n\nGood:\n\n~~~go\ngood()\n~~~\n\n### Example 2\n\npair 2 is not shown: \\<gone\\>\n"
	if !strings.Contains(string(page.Data), want) {
		t.Errorf("the page lacks %q:\n%s", want, page.Data)
	}
	src.ReplacedBy = "go.errors.2"
	with, err := b.rulePage(src)
	if err != nil {
		t.Fatal(err)
	}
	src.Why, src.Pairs = ruleReason{}, nil
	without, err := b.rulePage(src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(with.Data), "##") || string(with.Source) != string(without.Source) {
		t.Errorf("a replaced rule's explanation shows on its page or in its source:\n%s\n%s", with.Data, with.Source)
	}
}
