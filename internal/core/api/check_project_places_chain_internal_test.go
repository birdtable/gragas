package coreapi

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestATightenedBindingStaysTightOnceFilled: the project's side picks its
// bindings by the chain the release does. Risk: a child tightens a binding
// with a place and the merge writes the parent's severity again.
func TestATightenedBindingStaysTightOnceFilled(t *testing.T) {
	t.Parallel()
	bound := func(severity model.Severity, tightens model.RuleID) []model.Binding {
		return []model.Binding{{Tool: "standin", Target: "go", Key: "k", Severity: severity, Tightens: tightens,
			Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}}}
	}
	parent := model.Rule{ID: "go.a.1", Status: model.Active, Bindings: bound(model.SeverityWarning, "")}
	child := model.Rule{ID: "go.b.1", Status: model.Active, Bindings: bound(model.SeverityError, "go.a.1")}
	for name, rules := range map[string][]model.Rule{"the parent first": {parent, child}, "the child first": {child, parent}} {
		book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}}}, Rules: rules}
		f, err := newPlaceFill(book, map[string]any{"views": []any{"web/**"}})
		if err != nil {
			t.Fatal(err)
		}
		entries, placed := f.entries(link.ChainOf(book, nil), func(model.RuleID, model.Binding) bool { return true })
		if !placed || len(entries) != 1 || len(entries[0].Bound) != 1 || entries[0].Binding.Severity != model.SeverityError {
			t.Errorf("%s: the entries are %+v, placed %v; want the child's alone", name, entries, placed)
		}
	}
}

// TestTwoPlacesForOneSpotAreRefusedAtTheRelease: the fills of a tool are joined
// with the examples. Risk: the release passes and the first project that names
// both places cannot be set up.
func TestTwoPlacesForOneSpotAreRefusedAtTheRelease(t *testing.T) {
	t.Parallel()
	book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{
		{ID: "one", Shape: "paths", Example: `["a/**"]`},
		{ID: "two", Shape: "paths", Example: `["b/**"]`},
	}}}
	entry := func(at string, options map[string]any) link.Entry {
		bound := func(rule model.RuleID, place string) link.Bound {
			return link.Bound{Rule: rule, Binding: model.Binding{Key: "k", Options: options, Fills: map[string]any{at: place}}}
		}
		a, b := bound("go.a.1", "one"), bound("go.b.1", "two")
		return link.Entry{Binding: a.Binding, Bound: []link.Bound{a, b}}
	}
	whole := []link.Entry{entry("/files", map[string]any{"files": nil})}
	if err := joinFills(book, "standin", whole); err == nil || !strings.Contains(err.Error(), "do not join once filled") {
		t.Errorf("two places for one whole option: %v; want a refusal", err)
	}
	// a list is equal whole, so one item from two places does not join either
	item := []link.Entry{entry("/deny/0", map[string]any{"deny": []any{nil}})}
	if err := joinFills(book, "standin", item); err == nil || !strings.Contains(err.Error(), "do not join once filled") {
		t.Errorf("two places for one item: %v; want a refusal", err)
	}
	both := func(rule model.RuleID) link.Bound {
		return link.Bound{Rule: rule, Binding: model.Binding{Key: "k", Options: map[string]any{"deny": []any{nil, nil}}, Fills: map[string]any{"/deny/0": "one", "/deny/1": "two"}}}
	}
	listed := []link.Entry{{Binding: both("go.a.1").Binding, Bound: []link.Bound{both("go.a.1"), both("go.b.1")}}}
	if err := joinFills(book, "standin", listed); err != nil {
		t.Errorf("two places in one list: %v; want them joined", err)
	}
	named := []link.Entry{
		entry("/rules/x/deny/0", map[string]any{"rules": map[string]any{"x": map[string]any{"deny": []any{nil}}}}),
		entry("/rules/y/deny/0", map[string]any{"rules": map[string]any{"y": map[string]any{"deny": []any{nil}}}}),
	}
	one := []link.Entry{{Binding: named[0].Bound[0].Binding, Bound: []link.Bound{named[0].Bound[0], named[1].Bound[1]}}}
	values, groups := examples(book.Vocabulary.Places)
	places, err := link.Named(values, book.Vocabulary.Places, groups)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []*model.Binding{&one[0].Binding, &one[0].Bound[0].Binding, &one[0].Bound[1].Binding} {
		b.Tool, b.Key, b.MembersAdd = "golangci-lint", "depguard", []string{"rules"}
	}
	done, err := link.Complete(one, places, false, func(model.RuleID) bool { return false })
	if err != nil || len(done.Entries) != 1 {
		t.Fatalf("two lists of two names: %+v, %v; want one entry", done, err)
	}
	if lists, _ := done.Entries[0].Binding.Options["rules"].(map[string]any); len(lists) != 2 {
		t.Errorf("two lists of two names are %v; want both", done.Entries[0].Binding.Options)
	}
}

// factsOnlyPlugin is a plugin whose facts are all a test reads: any call panics.
type factsOnlyPlugin struct {
	port.Plugin
	facts plugin.Tool
}

func (m factsOnlyPlugin) Manifest() plugin.Tool { return m.facts }

// TestAnExtendingToolsPlaceIsNeverHeldAndIsSaid. Risk: a rule that fills a
// place reads as held in a config no place was written into.
func TestAnExtendingToolsPlaceIsNeverHeldAndIsSaid(t *testing.T) {
	t.Parallel()
	book := model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}}},
		Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k", Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}},
		}}},
	}
	f, err := newPlaceFill(book, map[string]any{"views": []any{"web/**"}})
	if err != nil {
		t.Fatal(err)
	}
	p := factsOnlyPlugin{facts: plugin.Tool{Tool: "standin", Extends: true, Targets: []plugin.Target{plugin.TargetSource}}}
	f.complete(context.Background(), nil, release.Fetched{}, p, []audit.Binding{{Rule: "go.a.1", Tool: "standin", Key: "k"}}, releaseSide{map[string][]byte{}, map[string]string{}, nil})
	if !f.waits[waitingBinding{"go.a.1", "standin", "k"}] || len(f.rows) != 1 || !strings.Contains(f.rows[0].Msg, "go.a.1 isn't held") {
		t.Errorf("waits %v, lines %v; want the binding left out and its rule named", f.waits, f.rows)
	}
	// an exempting place the pin does not name is not "held everywhere" either
	book.Vocabulary.Places[0].Exempts = true
	if f, err = newPlaceFill(book, nil); err != nil {
		t.Fatal(err)
	}
	f.complete(context.Background(), nil, release.Fetched{}, p, []audit.Binding{{Rule: "go.a.1", Tool: "standin", Key: "k"}}, releaseSide{map[string][]byte{}, map[string]string{}, nil})
	if len(f.rows) != 1 || !strings.Contains(f.rows[0].Msg, "go.a.1 isn't held") {
		t.Errorf("lines %v; want the one line that the rule is not held", f.rows)
	}
}
