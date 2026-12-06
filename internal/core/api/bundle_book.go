package coreapi

// A pinned release's rules, read from its held bundle (the lock's
// bundle_digest holds it, heldToLock) as the book explain and tools read
// them, in place of the release's YAML. It carries what they read: the rules
// with their statements, scope and bindings, the exclusions, the identity's
// urls, parent and tested set, and the structure's parts and kinds. It
// carries no history, terms or proofs: nothing here reads them.

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// bundleBook is the book a release's bundle says. The parent's source is not
// in a bundle (its extends names the rulebook, version and content hash
// alone), so Identity.Extends has none: withParentSource gives it.
func bundleBook(doc mc.BundleDocument) model.Book {
	id := doc.Identity
	book := model.Book{Identity: model.RulebookIdentity{
		Name: string(id.Name), Version: string(id.Version), Kind: model.IdentityKind(id.Kind),
		DocsURL: urlText(id.DocsURL), ExplorerURL: urlText(id.ExplorerURL),
		Tested: testedOf(doc.TestedSet),
	}}
	if e := id.Extends; e != nil {
		book.Identity.Extends = &model.Extends{Rulebook: string(e.Rulebook), Version: string(e.Version), ContentHash: model.Digest(e.ContentHash)}
	}
	book.Rules = make([]model.Rule, 0, len(doc.Rules))
	at := map[model.RuleID]int{}
	for _, r := range doc.Rules {
		at[model.RuleID(r.ID)] = len(book.Rules)
		book.Rules = append(book.Rules, ruleOf(r))
	}
	attach(book.Rules, at, doc.Bindings)
	for _, x := range doc.Exclusions {
		e := model.Exclusion{Overlay: string(x.Overlay), Rule: model.RuleID(x.Rule), Number: x.Number, Decision: string(x.Decision), Who: string(x.Who), When: string(x.When)}
		if l := x.Lifted; l != nil {
			e.Lifted = &model.Lifted{Decision: string(l.Decision), Who: string(l.Who), When: string(l.When)}
		}
		book.Exclusions = append(book.Exclusions, e)
	}
	book.Structure = structureOf(doc.Structure)
	return book
}

func ruleOf(r mc.Rule) model.Rule {
	out := model.Rule{ID: model.RuleID(r.ID), Statement: string(r.Statement), Strength: model.Strength(r.Strength), Status: model.Status(r.Status)}
	for _, a := range r.Aliases {
		out.Aliases = append(out.Aliases, model.RuleID(a))
	}
	if s := r.Scope; s != nil {
		out.Scope = &model.RuleScope{}
		for _, v := range s.Parts {
			out.Scope.Parts = append(out.Scope.Parts, string(v))
		}
		for _, v := range s.Paths {
			out.Scope.Paths = append(out.Scope.Paths, string(v))
		}
		for _, v := range s.Kinds {
			out.Scope.Kinds = append(out.Scope.Kinds, string(v))
		}
	}
	return out
}

func urlText(u *mc.URL) string {
	if u == nil {
		return ""
	}
	return string(*u)
}

func testedOf(t mc.TestedSet) *model.Tested {
	out := &model.Tested{MinEngine: string(t.MinimumEngine)}
	for _, v := range t.Tools {
		out.Tools = append(out.Tools, model.Version{Name: string(v.Tool), Version: string(v.Version)})
	}
	for _, v := range t.Plugins {
		out.Plugins = append(out.Plugins, model.Version{Name: string(v.Plugin), Version: string(v.Version)})
	}
	for _, v := range t.Kits {
		out.Kits = append(out.Kits, model.Version{Name: string(v.Kit), Version: string(v.Version)})
	}
	for _, v := range t.Adapters {
		out.Adapters = append(out.Adapters, model.Version{Name: string(v.Adapter), Version: string(v.Version)})
	}
	return out
}

func structureOf(s mc.Structure) model.Structure {
	var out model.Structure
	at := map[string]int{}
	for _, l := range s.Layers {
		at[string(l.Slug)] = len(out.Layers)
		out.Layers = append(out.Layers, model.Layer{Slug: string(l.Slug), Name: string(l.Name)})
	}
	for _, p := range s.Parts {
		if i, ok := at[string(p.Layer)]; ok {
			out.Layers[i].Parts = append(out.Layers[i].Parts, model.Part{Slug: string(p.Slug), Name: string(p.Name)})
		}
	}
	for _, k := range s.Kinds {
		out.Kinds = append(out.Kinds, model.ProgramKind{Slug: string(k.Slug), Name: string(k.Name)})
	}
	return out
}

var errNoParentSource = errors.New("no parent source")

// withParentSource gives the book's parent the source it is fetched from, read
// from the extends of the held copy's own identity file, and only when that
// extends names the same rulebook, version and content hash as the bundle's:
// the copy is held to the lock file by file, and the parent's content hash is
// checked when it is fetched, so a source can only say where to fetch, never
// what is read. A copy whose file names another parent, or none, is refused
// naming the parent the bundle gives. Nothing is taken from the child's pin.
func withParentSource(book *model.Book, held *model.Extends) error {
	e := book.Identity.Extends
	if e == nil {
		return nil
	}
	if held == nil || held.Rulebook != e.Rulebook || held.Version != e.Version || held.ContentHash != e.ContentHash || held.Source == "" {
		return fmt.Errorf("%w: the release's bundle names the parent %s %s (%s), and its rulebook.yaml does not name that parent with a source", errNoParentSource, e.Rulebook, e.Version, e.ContentHash)
	}
	e.Source = held.Source
	return nil
}
