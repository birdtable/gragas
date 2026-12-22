package project_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARuleFileStaysWithinItsBudget: a file holds its rules with their pages,
// without the pages where those do not fit, and past that as many rules as fit
// and the count of the rest.
func TestARuleFileStaysWithinItsBudget(t *testing.T) {
	t.Parallel()
	group := func(n int) model.RuleGroup {
		g := model.RuleGroup{Rulebook: "b", Part: "go", Tags: []string{"language:go", "role:test"}, Patterns: []string{"**/*_test.go"}}
		for i := range n {
			g.Rules = append(g.Rules, model.GroupRule{ID: fmt.Sprintf("go.a.%d", i), Statement: "do it", Page: fmt.Sprintf("https://rules.example/go.a.%d", i)})
		}
		return g
	}
	comma := ","
	harness := plugin.HarnessSpec{Folder: ".harness", Index: "rules.md", FilePattern: &plugin.FilePattern{Field: "applies", Separator: &comma}}
	for _, tc := range []struct {
		name      string
		n         int
		has, lack string
	}{
		{"all with pages", 2, "go.a.1: do it https://rules.example/go.a.1\n", "more"},
		{"pages left out", 100, "go.a.99: do it\n", "https://"},
		{"rules counted", 1000, "more: `gragas explain <path>`", "go.a.999:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := project.AgentRules([]model.RuleGroup{group(tc.n)}, harness, project.AgentRulesBudget)
			if len(got) != 1 || got[0].Path != ".harness/b-go-language-go+role-test.md" {
				t.Fatalf("files = %v", got)
			}
			text := got[0].Text
			if len(text) > project.AgentRulesBudget || !strings.HasPrefix(text, "---\napplies: \"**/*_test.go\"\n---\n") ||
				!strings.Contains(text, tc.has) || strings.Contains(text, tc.lack) {
				t.Errorf("%d rules, %d bytes:\n%.400s", tc.n, len(text), text)
			}
		})
	}
}

// TestAHarnessWithNoPatternHasNoRuleFile: a one-file harness, such as a
// reviewer's, gets its index file alone.
func TestAHarnessWithNoPatternHasNoRuleFile(t *testing.T) {
	t.Parallel()
	groups := []model.RuleGroup{{Rulebook: "b", Part: "go", Patterns: []string{"**"}, Rules: []model.GroupRule{{ID: "go.a.1", Statement: "do it"}}}}
	if got := project.AgentRules(groups, plugin.HarnessSpec{Folder: ".harness", Index: "review.md"}, project.AgentRulesBudget); len(got) != 0 {
		t.Errorf("files = %v, want none", got)
	}
}

// TestAReviewFilePastItsBudgetDropsTheCodeAndThenCounts: the pairs go first,
// each rule then naming the command that shows its pair, and then the rules
// that do not fit are counted.
func TestAReviewFilePastItsBudgetDropsTheCodeAndThenCounts(t *testing.T) {
	t.Parallel()
	code := model.PairText{File: "pairs/go.a.1/1/good.go", Text: strings.Repeat("x\n", 300)}
	rules := []model.ReviewRule{
		{ID: "go.a.1", Questions: []model.ReviewQuestion{{Question: "one?"}}, Pair: &model.RulePair{Number: 1, Good: code, Bad: code}},
		{ID: "go.a.2", Questions: []model.ReviewQuestion{{Question: "two?"}}},
	}
	short := project.ReviewFile(rules, 400)
	if len(short) > 400 || strings.Contains(short, "```") || !strings.Contains(short, "## go.a.2\n") || !strings.Contains(short, "`gragas explain go.a.1` shows its example pair.\n") {
		t.Errorf("past the budget = %d bytes, %q", len(short), short)
	}
	counted := project.ReviewFile(rules, 220)
	if len(counted) > 220 || strings.Contains(counted, "## go.a.2\n") || !strings.HasSuffix(counted, " more: `gragas query review-rules` names the rules only a review holds.\n") {
		t.Errorf("far past the budget = %d bytes, %q", len(counted), counted)
	}
}

// TestAPairsFileNameStaysOnItsLine: a name a rulebook chose starts no line of
// its own, and names the fence's language only when it is letters and digits.
func TestAPairsFileNameStaysOnItsLine(t *testing.T) {
	t.Parallel()
	bad := model.PairText{File: "pairs/go.a.1/1/good.`x\n## gone", Text: "a\n"}
	got := project.ReviewFile([]model.ReviewRule{{ID: "go.a.1", Pair: &model.RulePair{Number: 1, Good: bad, Bad: bad}}}, 4096)
	if strings.Contains(got, "\n## gone") || !strings.Contains(got, "Good (pairs/go.a.1/1/good.`x ## gone):\n\n```\na\n```\n") {
		t.Errorf("review file = %q", got)
	}
}
