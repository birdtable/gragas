package link_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// listing is a structure that lists parts, in one layer.
func listing(parts ...string) model.Structure {
	ly := model.Layer{Slug: "l"}
	for _, p := range parts {
		ly.Parts = append(ly.Parts, model.Part{Slug: p})
	}
	return model.Structure{Layers: []model.Layer{ly}}
}

// TestEachLayerAddsRulesOnlyInItsOwnPrefix: the overlay's own rules stand in
// a part of its own, beside a tightening of the parent's rule and an imported
// rule, and the chain resolves. A rule in a part the other layer holds, from
// either side, and one id in both layers, are each an error naming both
// layers, and the entries beside them are still listed for the report. Risk:
// an overlay that adds a rule under its parent's prefix and is resolved as if
// the parent had written it, or a parent release that takes over the
// overlay's prefix unseen.
func TestEachLayerAddsRulesOnlyInItsOwnPrefix(t *testing.T) {
	t.Parallel()
	parent := layer("base",
		model.Rule{ID: "a.b.1", Bindings: []model.Binding{bnd("k1", 1)}},
		model.Rule{ID: "a.c.2", Bindings: []model.Binding{bnd("k2", 1)}})
	tight := bnd("k1", 2)
	tight.Tightens = "a.b.1"
	own := func(rules ...model.Rule) model.Book {
		b := layer("over", append([]model.Rule{{ID: "o.b.1", Bindings: []model.Binding{tight}}}, rules...)...).Book
		b.Structure = listing("o")
		return b
	}
	listed := func() model.Book {
		b := layer("over").Book
		b.Structure = listing("o")
		return b
	}
	imported := model.Rule{ID: "a.q.1", Origin: model.Imported, Bindings: []model.Binding{bnd("k3", 1)}}
	if _, err := link.Resolve(own(imported), []model.ChainLayer{parent}); err != nil {
		t.Fatalf("the control: %v", err)
	}
	for name, tc := range map[string]struct {
		book    model.Book
		parents []model.ChainLayer
		want    string
	}{
		"the overlay adds a rule in the parent's part": {
			own(model.Rule{ID: "a.x.1", Bindings: []model.Binding{bnd("k9", 1)}}), []model.ChainLayer{parent},
			"layer over: rule a.x.1 is in the part a, which layer base holds",
		},
		"the parent wrote a rule in the part the overlay writes in": {
			own(), []model.ChainLayer{layer("base", append(slices.Clone(parent.Book.Rules), model.Rule{ID: "o.z.1"})...)},
			"layer over: rule o.b.1 is in the part o, which layer base holds",
		},
		"the parent wrote a rule in a part the overlay only lists": {
			listed(), []model.ChainLayer{layer("base", append(slices.Clone(parent.Book.Rules), model.Rule{ID: "o.z.1"})...)},
			"layer base: rule o.z.1 is in the part o, which layer over holds",
		},
		"one id in both layers": {
			own(model.Rule{ID: "a.b.1", Bindings: []model.Binding{bnd("k8", 1)}}), []model.ChainLayer{parent},
			"layer over: rule a.b.1 is defined by layer base too",
		},
	} {
		got, err := link.Resolve(tc.book, tc.parents)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to say %q", name, err, tc.want)
		}
		if strings.Join(got.Layers, ",") != "base,over" || len(got.Entries) == 0 {
			t.Errorf("%s: the report lost its layers or entries: %+v", name, got)
		}
	}
}

// TestGeneratedChainsResolveTheSameAndKeepTheirPrefixes (tests.generated.2):
// over generated chains of one and two layers, every entry's layer is in the
// chain, an excluded entry is one an earlier layer set, the same input gives
// the same output, and the chain is refused exactly when a part or an id is
// held by both layers, as worked out here apart from link. Risk: a prefix
// check that misses a shape the examples above do not draw, or one that
// refuses a clean chain.
func TestGeneratedChainsResolveTheSameAndKeepTheirPrefixes(t *testing.T) {
	t.Parallel()
	r := rng(0x2545f4914f6cdd1d)
	keys := []string{"k1", "k2", "k3"}
	for i := range 3000 {
		var parents []model.ChainLayer
		var held []model.RuleID
		parentParts := map[string]bool{}
		if r.n(4) > 0 {
			var rules []model.Rule
			for n := range 1 + r.n(4) {
				p := []string{"a", "b"}[r.n(2)]
				if r.n(8) == 0 {
					p = "o" // the parent takes a part the overlay may hold
				}
				id := model.RuleID(fmt.Sprintf("%s.c.%d", p, n+1))
				parentParts[p] = true
				held = append(held, id)
				rules = append(rules, model.Rule{ID: id, Bindings: []model.Binding{bnd(keys[r.n(len(keys))], r.n(3))}})
			}
			parents = []model.ChainLayer{layer("base", rules...)}
		}
		book := layer("over").Book
		book.Structure = listing("o")
		ownParts := map[string]bool{"o": true}
		ids := map[model.RuleID]bool{}
		for n := range r.n(4) {
			p := "o"
			if r.n(6) == 0 {
				p = []string{"a", "b"}[r.n(2)] // the overlay strays into the parent's
			}
			id := model.RuleID(fmt.Sprintf("%s.c.%d", p, n+1+r.n(2)*10))
			if ids[id] {
				continue
			}
			ids[id] = true
			ownParts[p] = true
			b := bnd(keys[r.n(len(keys))], r.n(3))
			if len(held) > 0 && r.n(3) == 0 {
				b.Tightens = held[r.n(len(held))]
			}
			book.Rules = append(book.Rules, model.Rule{ID: id, Bindings: []model.Binding{b}})
		}
		for n, id := range held {
			if r.n(4) == 0 {
				book.Exclusions = append(book.Exclusions, model.Exclusion{Overlay: "over", Rule: id, Number: n + 1, Decision: "d"})
			}
		}
		fault := false
		for p := range parentParts {
			fault = fault || ownParts[p]
		}
		for _, id := range held {
			fault = fault || ids[id]
		}

		got, err := link.Resolve(book, parents)
		again, err2 := link.Resolve(book, parents)
		if !reflect.DeepEqual(got, again) || fmt.Sprint(err) != fmt.Sprint(err2) {
			t.Fatalf("case %d: two runs differ: %+v, %v and %+v, %v", i, got, err, again, err2)
		}
		if (err != nil) != fault {
			t.Fatalf("case %d: err = %v, want a refusal %v\nparent %+v\nbook %+v", i, err, fault, parents, book.Rules)
		}
		layers := map[string]bool{}
		for _, l := range got.Layers {
			layers[l] = true
		}
		for _, e := range got.Entries {
			if !layers[e.Layer] {
				t.Fatalf("case %d: an entry of layer %q, which is not in the chain %v", i, e.Layer, got.Layers)
			}
			if e.How == model.ResolvedExcluded && e.Layer == "over" {
				t.Fatalf("case %d: the overlay's own entry %s is excluded", i, e.Rule)
			}
		}
	}
}
