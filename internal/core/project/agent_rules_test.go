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
			got, err := project.AgentRules([]model.RuleGroup{group(tc.n)}, harness, project.AgentRulesBudget)
			if err != nil || len(got) != 1 || got[0].Path != ".harness/b-go-language-go+role-test.md" {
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
	if got, err := project.AgentRules(groups, plugin.HarnessSpec{Folder: ".harness", Index: "review.md"}, project.AgentRulesBudget); err != nil || len(got) != 0 {
		t.Errorf("files = %v, %v, want none", got, err)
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

// TestNoTwoRuleFilesHaveOneName: a name of letters, digits and hyphens reads
// as its words, and two groups never share one.
func TestNoTwoRuleFilesHaveOneName(t *testing.T) {
	t.Parallel()
	harness := plugin.HarnessSpec{Folder: ".harness", Index: "rules.md", FilePattern: &plugin.FilePattern{Field: "applies"}}
	for _, tc := range []struct {
		name        string
		first, next []string
		want        []string
	}{
		{"plain words", []string{"language:go"}, []string{"role:test"}, []string{"b-go-language-go.md", "b-go-role-test.md"}},
		{"a slash is not a hyphen", []string{"part:a/b"}, []string{"part:a-b"}, []string{"b-go-part-a_2fb.md", "b-go-part-a-b.md"}},
		{"words that read the same end in a digest", []string{"a:b-c"}, []string{"a-b:c"}, []string{"b-go-a-b-c_", "b-go-a-b-c_"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := project.AgentRules([]model.RuleGroup{{Rulebook: "b", Part: "go", Tags: tc.first}, {Rulebook: "b", Part: "go", Tags: tc.next}}, harness, project.AgentRulesBudget)
			if err != nil || len(got) != 2 || got[0].Path == got[1].Path {
				t.Fatalf("files = %v, %v", got, err)
			}
			for i, want := range tc.want {
				if !strings.HasPrefix(got[i].Path, ".harness/"+want) {
					t.Errorf("path = %q, want %q", got[i].Path, want)
				}
			}
		})
	}
}

// TestAPatternIsNeverReadAsTwoByItsSeparator: one that holds the separator is
// written as the patterns its braces stand for, and is refused where it has
// none that do without it.
func TestAPatternIsNeverReadAsTwoByItsSeparator(t *testing.T) {
	t.Parallel()
	harness := plugin.HarnessSpec{Folder: ".harness", Index: "rules.md", FilePattern: &plugin.FilePattern{Field: "applies"}}
	for _, tc := range []struct{ name, pattern, want, says, sep string }{
		{"braces are expanded", "**/*.{ts,tsx}", "applies: \"**/*.ts,**/*.tsx\"\n", "", ","},
		{"nested braces are expanded", "{a,b{c,d}}/x", "applies: \"a/x,bc/x,bd/x\"\n", "", ","},
		{"a comma outside braces is refused", "a,b/*.go", "", `"a,b/*.go"`, ","},
		{"a comma in a class is refused", "a[,]/*.go", "", `"a[,]/*.go"`, ","},
		{"braces are expanded where a blank follows the comma", "**/*.{ts,tsx}", "applies: \"**/*.ts, **/*.tsx\"\n", "", ", "},
		{"a comma with no blank is refused where a blank follows the comma", "a,b/*.go", "", `"a,b/*.go"`, ", "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			harness := harness
			field := *harness.FilePattern
			field.Separator = &tc.sep
			harness.FilePattern = &field
			got, err := project.AgentRules([]model.RuleGroup{{Rulebook: "b", Part: "go", Patterns: []string{tc.pattern}}}, harness, project.AgentRulesBudget)
			if tc.says != "" {
				if err == nil || !strings.Contains(err.Error(), tc.says) {
					t.Fatalf("err = %v, want %s named", err, tc.says)
				}
				return
			}
			if err != nil || !strings.Contains(got[0].Text, tc.want) {
				t.Errorf("files = %v, %v; want %q", got, err, tc.want)
			}
		})
	}
}
