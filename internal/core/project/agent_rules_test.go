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
	harness := plugin.HarnessSpec{Folder: ".harness", Index: "rules.md", FilePattern: plugin.FilePattern{Field: "applies", Separator: &comma}}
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
