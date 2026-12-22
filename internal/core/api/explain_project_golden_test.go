package coreapi

import (
	"encoding/json"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// goldenJSON is v as the indented document a person reads, held under name.
func goldenJSON(t *testing.T, name string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	configtest.Golden(t, name+".golden", append(b, '\n'))
}

// goldenRead is a project read over a preset that holds one rule at each of
// five entries of a tool's config, one of them dropped by an overlay, with the
// base addresses the identity gives, so each word is said with its text and links.
func goldenRead() *projectRead {
	pre := func(key string) project.IndexBinding {
		b := boundEntry("go.errors.1", key)
		b.Layer, b.Decision = "base", "d1"
		return b
	}
	dropped := pre("linters.errcheck")
	dropped.Excluded, dropped.Overlay, dropped.Dropped = true, "acme", "dec-7"
	return readOfPreset("https://docs.example/rules", "https://explore.example",
		pre("linters.errorlint"), pre("linters.gosec"), pre("linters.govet"), pre("linters.staticcheck"), dropped)
}

// goldenWords is one observation of each word, in the order the words are
// listed, each through the read's own text and links.
func goldenWords(r *projectRead) []model.ObservedEntry {
	obs := func(key string, w model.ObservationWord, p model.Provenance) model.ObservedEntry {
		return r.observed("golangci-lint", model.TargetType("config"), model.Observation{Key: key, Word: w, Provenance: p})
	}
	base := model.Provenance{Layer: "base", Decision: "d1"}
	return []model.ObservedEntry{
		obs("linters.errorlint", model.ObservedAsSet, base),
		obs("linters.gosec", model.ObservedTighter, base),
		obs("linters.govet", model.ObservedWeaker, base),
		obs("linters.staticcheck", model.ObservedAbsent, base),
		obs("linters.unused", model.ObservedUnmapped, model.Provenance{}),
		obs("linters.errcheck", model.ObservedExcluded, model.Provenance{Layer: "base", Decision: "d1", ExcludedBy: &model.ExcludedBy{Overlay: "acme", Decision: "dec-7"}}),
	}
}

// TestTheProjectExplainDocumentHasAGoldenForEachSubjectAndEachWord: the
// document under --json for a config line, a rule (asked by an alias it had),
// a rule no tool enforces and that has no example, and a path, each holding one observation of every word (as-set, tighter,
// weaker, absent, unmapped, excluded) with its text, links and provenance, and
// the tools document holding the same six, each against its golden
// (cli.output.3). Risk: a word, a sentence or a link that changes in a project's
// explain or tools with no golden to say so.
func TestTheProjectExplainDocumentHasAGoldenForEachSubjectAndEachWord(t *testing.T) {
	t.Parallel()
	words := goldenWords(goldenRead())
	for _, tc := range []struct {
		name string
		e    model.ProjectExplained
	}{
		{"explain-project-entry", model.ProjectExplained{Asked: "golangci-lint linters.errorlint", Subject: model.SubjectEntry, Release: "1.2.0", Observations: words}},
		{"explain-project-rule", model.ProjectExplained{Asked: "go.errors.9", Subject: model.SubjectRule, Release: "1.2.0", Rule: "go.errors.1", Observations: words,
			Says: &model.RuleText{Rule: "go.errors.1", Statement: "Wrap errors you return.", Status: "active",
				Reasoning: &model.Reasoning{Definition: "An error says what failed.", Pros: []string{"The cause is kept."}, Cons: []string{"A line more."}, Decision: "d1"},
				HeldBy:    []model.HeldBy{{Tool: "golangci-lint", Keys: []string{"linters.errorlint"}}},
				Pair: &model.RulePair{Number: 1, Installed: "node_modules/@example/rulebook",
					Good: model.PairText{File: "pairs/go.errors.1/1/good.go", Text: "return fmt.Errorf(\"read: %w\", err)\n"},
					Bad:  model.PairText{File: "pairs/go.errors.1/1/bad.go", Text: "return err\n"}}}}},
		{"explain-project-rule-untooled", model.ProjectExplained{Asked: "go.naming.2", Subject: model.SubjectRule, Release: "1.2.0", Observations: []model.ObservedEntry{},
			Says: &model.RuleText{Rule: "go.naming.2", Statement: "Name a package for what it holds.", Status: "active", Reasoning: &model.Reasoning{}, HeldBy: []model.HeldBy{},
				NoPair: "the release holds no example pair for the rule"}}},
		{"explain-project-path", model.ProjectExplained{Asked: "internal/a/x.go", Subject: model.SubjectPath, Release: "1.2.0", Observations: words,
			Rules: []model.PathRule{
				{Rule: "go.errors.1", Statement: "Wrap errors you return.", Status: "active", HeldBy: []model.HeldBy{{Tool: "golangci-lint", Keys: []string{"linters.errorlint", "linters.errcheck"}}}},
				{Rule: "go.naming.2", Statement: "Name a package for what it holds.", Status: "proposed", HeldBy: []model.HeldBy{}},
			},
			NotRead: []model.NotRead{{Tool: "eslint", Why: "its config loads code, which no plugin of the project allows"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			goldenJSON(t, tc.name, ProjectExplainDocument(tc.e))
		})
	}
	t.Run("tools-project", func(t *testing.T) {
		t.Parallel()
		goldenJSON(t, "tools-project", ProjectToolsDocument(model.ProjectTools{Release: "1.2.0", Tools: []model.ProjectTool{
			{Tool: "golangci-lint", Files: []string{".golangci.yml"}, Observations: words},
		}}))
	})
}
