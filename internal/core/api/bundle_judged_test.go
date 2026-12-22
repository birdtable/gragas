package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestABundledDecisionNamesNoWinner holds a conflict that a decision of the
// source settles to be open in the bundle's book: the bundle names the entry
// the decision cites and not the rule that wins. Risk: a project reads a side
// as chosen that nothing in the release names.
func TestABundledDecisionNamesNoWinner(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "parity/repo", true)
	var sides []model.RuleID
	b.Book.Rules = slices.Clone(b.Book.Rules)
	for i, r := range b.Book.Rules {
		if r.Status != model.Active || len(sides) == 2 {
			continue
		}
		severity := []model.Severity{model.SeverityError, model.SeverityWarning}[len(sides)]
		b.Book.Rules[i].Bindings = append(slices.Clone(r.Bindings), model.Binding{
			Tool: "lint", Key: "k", Target: model.TargetSource, Severity: severity, Rung: 1, RunPoint: model.RunPush,
		})
		sides = append(sides, r.ID)
	}
	b.Book.Rules[slices.IndexFunc(b.Book.Rules, func(r model.Rule) bool { return r.ID == sides[0] })].Relations =
		&model.Relations{Conflicts: []model.RuleID{sides[1]}}
	b.Book.Decisions = append(slices.Clone(b.Book.Decisions), model.Decision{
		Slug: "lint-k", Title: "t", Text: "x", Who: "alex", Date: "2026-01-02",
		Cites: &model.Cites{Rules: []model.RuleID{sides[0]}, Bindings: []string{string(sides[0]) + " lint k"}},
	})
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatalf("BundleDoc: %v", err)
	}
	for name, c := range map[string]struct {
		book model.Book
		open bool
	}{"the source": {b.Book, false}, "the bundle": {coreapi.BundleBook(doc), true}} {
		got := link.Conflicts(c.book, nil)
		i := slices.IndexFunc(got, func(x model.Conflict) bool { return x.Entry.Key == "k" })
		if i < 0 || got[i].Open() != c.open {
			t.Errorf("the conflicts of %s = %+v, want one on lint k with open %v", name, got, c.open)
		}
	}
}

// TestABundledRetiredTermAllowsNoLiteral holds the names check of a release to
// the source's: a retired term's literal is allowed by neither. Risk: a
// release allows in a project what its rulebook refuses.
func TestABundledRetiredTermAllowsNoLiteral(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "parity/repo", true)
	b.Book.Terms = []model.Term{
		{Slug: "kept", Definition: "d", Literal: "kept-word"},
		{Slug: "gone", Definition: "d", Literal: "gone-word", Status: model.Retired},
	}
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatalf("BundleDoc: %v", err)
	}
	got := format.Literals(coreapi.BundleBook(doc).Terms)
	if want := []string{"kept-word", "{kept}"}; !slices.Equal(got, want) {
		t.Errorf("the literals of the bundle's terms = %q, want %q", got, want)
	}
}
