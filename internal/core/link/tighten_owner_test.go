package link

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestABorrowerGivesNoOwner: an owner is a place the ban does not hold, so a
// borrowed binding takes none and no other one. Leaving it out tightens.
func TestABorrowerGivesNoOwner(t *testing.T) {
	t.Parallel()
	file, folder := &model.BindingOwner{What: "w"}, &model.BindingOwner{What: "w", Place: "folder"}
	with := func(o *model.BindingOwner) model.Binding {
		return model.Binding{Tool: "t", Target: "repo", Key: "k", Severity: model.SeverityError, Owner: o}
	}
	for claim, tc := range map[string]struct {
		was, next *model.BindingOwner
		refused   bool
		same      bool
	}{
		"the same owner stands":          {was: file, next: &model.BindingOwner{What: "w"}, same: true},
		"an owner left out tightens":     {was: file},
		"an owner added is refused":      {next: file, refused: true},
		"a folder for a file is refused": {was: file, next: folder, refused: true},
	} {
		same, against := Tighten(nil, with(tc.was), with(tc.next))
		if (against != nil && against.Field == FieldOwner) != tc.refused || same != tc.same {
			t.Errorf("%s: same %v, %+v", claim, same, against)
		}
	}
}

// ownerChain is a parent's binding at severity was, and a child's that
// tightens it at severity next and gives an owner.
func ownerChain(was, next model.Severity) (parent, child model.Rule) {
	b := model.Binding{Tool: "t", Target: "repo", Key: "k", Severity: was, Rung: 1}
	parent = model.Rule{ID: "p.a.1", Status: model.Active, Bindings: []model.Binding{b}}
	b.Severity, b.Tightens, b.Owner = next, "p.a.1", &model.BindingOwner{What: "w"}
	return parent, model.Rule{ID: "c.a.1", Status: model.Active, Bindings: []model.Binding{b}}
}

// TestAChildThatAddsAnOwnerTightensNothing: the parent's ban holds in every
// file, so the chain stays in conflict, and no decision names a winner of it.
func TestAChildThatAddsAnOwnerTightensNothing(t *testing.T) {
	t.Parallel()
	for claim, was := range map[string]model.Severity{
		"at a stricter severity": model.SeverityWarning,
		"at the same severity":   model.SeverityError,
	} {
		parent, child := ownerChain(was, model.SeverityError)
		child.Relations = &model.Relations{Conflicts: []model.RuleID{"p.a.1"}}
		book := model.Book{
			Rules:     []model.Rule{parent, child},
			Decisions: []model.Decision{{Cites: &model.Cites{Bindings: []string{"c.a.1 t k"}}}},
		}
		got := ChainOf(book, nil)
		if len(got.Tightened) != 0 || len(got.Conflicts) != 1 || !got.Conflicts[0].Open() ||
			!slices.Contains(got.Conflicts[0].Differs, model.DiffOwner) {
			t.Errorf("%s: %+v", claim, got)
		}
		// no decision settles it, so neither the fix nor the line sends the reader to one
		for _, f := range Findings(Facts{Book: book, Conflicts: got.Conflicts}) {
			if f.Kind == model.GateConflict && (strings.Contains(f.Fix, "decision") || strings.Contains(f.Fix, "same severity") || !strings.Contains(f.Fix, "leave the owner out of the binding that tightens")) {
				t.Errorf("%s: fix %q", claim, f.Fix)
			}
		}
		if why := ConflictRefusal(got.Conflicts[0], "v1.0.0").Why; !strings.Contains(why, "leave the owner out of the binding that tightens") || strings.Contains(why, "same owner") {
			t.Errorf("%s: refusal %q", claim, why)
		}
	}
}

// TestResolveRefusesAChildThatAddsAnOwner: the parent's entry stands, and the
// error names the layer and the rule.
func TestResolveRefusesAChildThatAddsAnOwner(t *testing.T) {
	t.Parallel()
	parent, child := ownerChain(model.SeverityError, model.SeverityError)
	got, err := Resolve(model.Book{Identity: model.RulebookIdentity{Name: "over"}, Rules: []model.Rule{child}},
		[]model.ChainLayer{{Name: "base", Book: model.Book{Rules: []model.Rule{parent}}}})
	if err == nil || !strings.Contains(err.Error(), "layer over: rule c.a.1") {
		t.Errorf("error %v", err)
	}
	if len(got.Entries) != 1 || got.Entries[0].Rule != "p.a.1" || got.Entries[0].Binding.Owner != nil {
		t.Errorf("entries %+v", got.Entries)
	}
}
