package link

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Resolve is the effective rulebook of a chain with provenance (S3, S8, A18):
// the layers are given as values, the root first, and the book is the last
// layer. It reads no file, calls no port and fetches nothing.
//
// A layer sets the entries of its own rules. An overlay's binding that
// tightens a parent's rule (Binding.Tightens) replaces the parent's entry of
// the same tool, target and key, and the entry reads "changed" by that layer;
// where the parent holds no such entry the binding is added as changed.
// An overlay's standing exclusion of a parent's rule marks each of its entries
// "excluded" with the decision, and they stay in the listing. An exclusion of
// a rule no earlier layer holds is an error naming the layer, and the entries
// beside it are for the report only. A binding that tightens a parent's entry
// and gives it an owner it does not have is such an error too, and the parent's
// entry stands.
//
// Each layer adds rules in its own prefix alone (S3, S4): a rule of one layer
// in a part another layer holds, and one id defined by two layers, are errors
// naming both layers (prefixes), and the entries beside them are for the
// report only.
func Resolve(book model.Book, parents []model.ChainLayer) (model.Resolved, error) {
	layers := append(slices.Clone(parents), model.ChainLayer{Name: book.Identity.Name, Book: book})
	out := model.Resolved{Entries: []model.ResolvedEntry{}}
	refused := prefixes(layers)
	held := map[model.RuleID]bool{} // the rules of the layers before this one
	for _, l := range layers {
		out.Layers = append(out.Layers, l.Name)
		refused = append(refused, setEntries(&out, l)...)
		for _, e := range l.Book.Exclusions {
			if e.Lifted != nil || e.Overlay != l.Name {
				continue
			}
			// A rule with no binding has no entry to mark, but an earlier layer
			// still holds it.
			if !exclude(&out, e, l.Name) && !held[e.Rule] {
				refused = append(refused, fmt.Errorf("layer %s: its exclusion %d names rule %s, which no earlier layer holds", l.Name, e.Number, e.Rule))
			}
		}
		for _, r := range l.Book.Rules {
			held[r.ID] = true
		}
	}
	return out, errors.Join(refused...)
}

// setEntries adds the entries of the layer's own rules: each binding sets its
// entry, and one that tightens a parent's replaces it. The errors are of those
// that would give a parent's entry an owner.
func setEntries(out *model.Resolved, l model.ChainLayer) (refused []error) {
	for _, r := range l.Book.Rules {
		for _, b := range r.Bindings {
			if b.Tightens != "" {
				found, err := change(out, b, l.Name, r.ID)
				if err != nil {
					refused = append(refused, err)
				}
				if found {
					continue
				}
			}
			how := model.ResolvedSet
			if b.Tightens != "" {
				how = model.ResolvedChanged
			}
			out.Entries = append(out.Entries, model.ResolvedEntry{Rule: r.ID, Binding: b, Layer: l.Name, How: how})
		}
	}
	return refused
}

// change replaces the entry the binding tightens and says whether it found
// one. An entry whose owner b would add to or change is found and left as it
// is, with the error.
func change(out *model.Resolved, b model.Binding, layer string, by model.RuleID) (bool, error) {
	for i, e := range out.Entries {
		if e.Rule == b.Tightens && sameKey(e.Binding, b) && e.How != model.ResolvedExcluded {
			if addsOwner(e.Binding, b) {
				return true, fmt.Errorf("layer %s: rule %s adds or changes the owner of rule %s at %s %s, and a borrowed ban holds in every file its own binding holds it in", layer, by, e.Rule, b.Tool, b.Key)
			}
			out.Entries[i] = model.ResolvedEntry{Rule: by, Binding: b, Layer: layer, How: model.ResolvedChanged}
			return true, nil
		}
	}
	return false, nil
}

// exclude marks every entry of the rule and says whether the chain held it.
func exclude(out *model.Resolved, x model.Exclusion, layer string) bool {
	found := false
	for i, e := range out.Entries {
		if e.Rule == x.Rule && e.Layer != layer {
			out.Entries[i].How, out.Entries[i].Decision, found = model.ResolvedExcluded, x.Decision, true
		}
	}
	return found
}

// sameKey says whether two bindings name one tool entry.
func sameKey(a, b model.Binding) bool {
	return a.Tool == b.Tool && a.Target == b.Target && a.Key == b.Key
}

// prefixes are the faults of a chain's prefixes: each id two layers define,
// then each layer's rule in a part another layer holds, in the order of the
// layers and their rules. A layer holds the parts its structure lists and the
// first word of each rule it wrote. An imported rule is namespaced by the
// rulebook it came from (S3), so it is held to no layer's parts and holds
// none.
func prefixes(layers []model.ChainLayer) []error {
	held := heldParts(layers)
	out := redefined(layers)
	said := map[sharedPart]bool{}
	for i, l := range layers {
		for _, r := range l.Book.Rules {
			if r.Origin != model.Imported {
				out = append(out, inHeldPart(layers, held, said, i, r.ID)...)
			}
		}
	}
	return out
}

// parts are the parts a layer holds: those it wrote a rule in, and those its
// structure lists.
type parts struct {
	wrote, listed map[string]bool
}

// heldParts are the parts each layer holds, in the order of the layers.
func heldParts(layers []model.ChainLayer) []parts {
	out := make([]parts, len(layers))
	for i, l := range layers {
		out[i] = parts{wrote: map[string]bool{}, listed: map[string]bool{}}
		for _, r := range l.Book.Rules {
			if r.Origin != model.Imported {
				out[i].wrote[partOf(r.ID)] = true
			}
		}
		for _, ly := range l.Book.Structure.Layers {
			for _, p := range ly.Parts {
				out[i].listed[p.Slug] = true
			}
		}
	}
	return out
}

// redefined are the errors of an id a later layer defines again.
func redefined(layers []model.ChainLayer) []error {
	definer := map[model.RuleID]int{}
	var out []error
	for i, l := range layers {
		for _, r := range l.Book.Rules {
			j, ok := definer[r.ID]
			if !ok {
				definer[r.ID] = i
				continue
			}
			if j != i {
				out = append(out, fmt.Errorf("layer %s: rule %s is defined by layer %s too, and one id names one rule across the chain", l.Name, r.ID, layers[j].Name))
			}
		}
	}
	return out
}

// sharedPart is a part two layers share, the earlier layer first.
type sharedPart struct {
	part        string
	first, then int
}

// inHeldPart are the errors of layer i's rule id standing in a part another
// layer holds. A part two layers share is said once, in said, by the layer
// whose rule stands in a part an earlier layer holds where there is one: a
// later layer that wrote a rule in the part says it itself.
func inHeldPart(layers []model.ChainLayer, held []parts, said map[sharedPart]bool, i int, id model.RuleID) []error {
	p := partOf(id)
	var out []error
	for j := range layers {
		earlier := j < i && (held[j].wrote[p] || held[j].listed[p])
		later := j > i && held[j].listed[p] && !held[j].wrote[p]
		k := sharedPart{p, min(i, j), max(i, j)}
		if !earlier && !later || said[k] {
			continue
		}
		said[k] = true
		out = append(out, fmt.Errorf("layer %s: rule %s is in the part %s, which layer %s holds, and each layer adds rules only in parts of its own", layers[i].Name, id, p, layers[j].Name))
	}
	return out
}

// partOf is the part of a rule's id, its first word.
func partOf(id model.RuleID) string {
	p, _, _ := strings.Cut(string(id), ".")
	return p
}
