package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failures: a rule scoped by a tag of another dimension holds where the
// tag is not declared, or is put out where it is.
func TestATagOfAnotherDimensionDecidesWhereARuleApplies(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.sql.1", Scope: &model.RuleScope{Tags: []string{"library:pgx"}}}
	for _, c := range []struct {
		tags []string
		want project.Verdict
	}{
		{[]string{"part:go"}, project.OutOfScope},
		{[]string{"part:go", "library:sqlx"}, project.OutOfScope},
		{[]string{"part:go", "library:pgx"}, project.InScope},
	} {
		if got := project.ScopeFrom(c.tags).Applies(rule).Verdict; got != c.want {
			t.Errorf("%v: verdict %d, want %d", c.tags, got, c.want)
		}
	}
}

// Planted failures: a declared tag does not bring the tag it implies, or one
// that tag implies.
func TestADeclaredTagCountsWithTheTagsItImplies(t *testing.T) {
	t.Parallel()
	book := model.Book{Vocabulary: model.Vocabulary{Tags: []model.VocabularyTag{
		{ID: "gin", Dimension: "framework", Implies: []string{"http"}},
		{ID: "http", Dimension: "library", Implies: []string{"kind.service"}},
		{ID: "kind.service", Dimension: "kind"},
	}}}
	scope := project.DeclaredScope(book, []string{"part:go", "framework:gin"})
	for _, rule := range []model.Rule{
		{ID: "go.http.1", Scope: &model.RuleScope{Tags: []string{"library:http"}}},
		{ID: "go.http.2", Scope: &model.RuleScope{Kinds: []string{"service"}}},
	} {
		if got := scope.Applies(rule).Verdict; got != project.InScope {
			t.Errorf("%s: verdict %d, want in scope", rule.ID, got)
		}
	}
}
