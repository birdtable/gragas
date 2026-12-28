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
	short := project.ReviewFile(rules, nil, 600)
	if len(short) > 600 || strings.Contains(short, "```") || !strings.Contains(short, "### go.a.2\n") || !strings.Contains(short, "`gragas explain go.a.1` shows its example pair.\n") {
		t.Errorf("past the budget = %d bytes, %q", len(short), short)
	}
	counted := project.ReviewFile(rules, nil, 450)
	if len(counted) > 450 || strings.Contains(counted, "### go.a.2\n") || !strings.Contains(counted, " more: `gragas query review-rules` names every rule a review holds.\n") {
		t.Errorf("far past the budget = %d bytes, %q", len(counted), counted)
	}
}

// TestAReviewFileHeadsEachGroupByItsPatterns: a rule stands under the patterns
// of its group, one that no group holds under the heading for every change, and
// one a tool checks too says that only its question is the reader's.
// Risk: a reader asks a rule of the wrong files, or does a tool's work again.
func TestAReviewFileHeadsEachGroupByItsPatterns(t *testing.T) {
	t.Parallel()
	rules := []model.ReviewRule{
		{ID: "go.a.1", ToolChecked: true, Questions: []model.ReviewQuestion{{Question: "one?"}}},
		{ID: "gates.a.1", Questions: []model.ReviewQuestion{{Question: "two?"}}},
	}
	groups := []model.RuleGroup{
		{Part: "go", Patterns: []string{"cmd/**", "internal/**"}, Rules: []model.GroupRule{{ID: "go.a.1"}}},
		{Part: "ts", Patterns: []string{"web/**"}, Rules: []model.GroupRule{{ID: "ts.a.1"}}},
	}
	got := project.ReviewFile(rules, groups, project.ReviewFileBudget)
	want := "\n## Every change\n\n### gates.a.1\n\nAsk: two?\n`gragas explain gates.a.1` shows its example pair.\n" +
		"\n## For files of the go part: \"cmd/**\", \"internal/**\"\n\n### go.a.1\n\nA tool checks this rule too: only the question is yours.\nAsk: one?\n`gragas explain go.a.1` shows its example pair.\n"
	if !strings.HasSuffix(got, want) || strings.Contains(got, "web/**") {
		t.Errorf("review file = %q, want it to end %q", got, want)
	}
}

// TestAPairsFileNameStaysOnItsLine: a name a rulebook chose starts no line of
// its own, and names the fence's language only when it is letters and digits.
func TestAPairsFileNameStaysOnItsLine(t *testing.T) {
	t.Parallel()
	bad := model.PairText{File: "pairs/go.a.1/1/good.`x\n## gone", Text: "a\n"}
	got := project.ReviewFile([]model.ReviewRule{{ID: "go.a.1", Pair: &model.RulePair{Number: 1, Good: bad, Bad: bad}}}, nil, 4096)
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

// TestAReviewFileFitsASkillFile: the bound stays under the 30,000 bytes a
// reviewer reads of a skill file it takes in.
// Risk: a bound raised past that, and a reviewer that skips the whole file.
func TestAReviewFileFitsASkillFile(t *testing.T) {
	t.Parallel()
	if project.ReviewFileBudget > 30000 {
		t.Errorf("ReviewFileBudget = %d, want 30000 at the most", project.ReviewFileBudget)
	}
}

// TestTheReviewFileSaysEveryCut: ten rules stand under two headings. Wherever
// the budget ends the file, it counts the rules that lack one of their places.
// Risk: a file cut in a second heading reads as whole.
func TestTheReviewFileSaysEveryCut(t *testing.T) {
	t.Parallel()
	var rules []model.ReviewRule
	var held []model.GroupRule
	for i := range 10 {
		id := fmt.Sprintf("go.a.%d", i+1)
		rules, held = append(rules, model.ReviewRule{ID: id}), append(held, model.GroupRule{ID: id})
	}
	groups := []model.RuleGroup{
		{Part: "go", Patterns: []string{"a/**"}, Rules: held},
		{Part: "go", Patterns: []string{"b/**"}, Rules: held},
	}
	whole := project.ReviewFile(rules, groups, 1<<20)
	second := strings.LastIndex(whole, "\n## ")
	sixth := strings.LastIndex(whole, "\n### go.a.6\n")
	more := func(n int) string {
		return fmt.Sprintf("\n%d more: `gragas query review-rules` names every rule a review holds.\n", n)
	}
	for name, tc := range map[string]struct{ budget, entries, left int }{
		"cut inside the second heading": {sixth + len(more(5)), 15, 5},
		"cut after the first heading":   {second + len(more(10)), 10, 10},
		"everything fits":               {len(whole), 20, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := project.ReviewFile(rules, groups, tc.budget)
			if len(got) > tc.budget || strings.Count(got, "\n### ") != tc.entries {
				t.Errorf("%d bytes of %d and %d entries, want %d:\n%s", len(got), tc.budget, strings.Count(got, "\n### "), tc.entries, got)
			}
			if tc.left == 0 && got != whole || tc.left > 0 && !strings.Contains(got, more(tc.left)) {
				t.Errorf("want %d counted as cut:\n%s", tc.left, got)
			}
		})
	}
}

// TestTheCutReviewFileKeepsWhatOnlyAReviewHolds: of two rules, the one a tool
// checks too stands first, and the budget has room for one.
// Risk: the question nobody else asks is the one that goes.
func TestTheCutReviewFileKeepsWhatOnlyAReviewHolds(t *testing.T) {
	t.Parallel()
	long := []model.ReviewQuestion{{Question: strings.Repeat("q", 200)}}
	rules := []model.ReviewRule{{ID: "go.a.1", ToolChecked: true, Questions: long}, {ID: "go.a.2"}}
	budget := len(project.ReviewFile(rules, nil, 1<<20)) - 1
	got := project.ReviewFile(rules, nil, budget)
	if len(got) > budget || !strings.Contains(got, "\n### go.a.2\n") || strings.Contains(got, "go.a.1") || !strings.Contains(got, "\n1 more: ") {
		t.Errorf("%d bytes of %d:\n%s", len(got), budget, got)
	}
}
