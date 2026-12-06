package contract

// A bundle read into the model's types: the copy a release's bundle gives
// explain and tools, in place of its YAML. It only copies, field by field, and
// decides nothing: a list is mapped whole, and an optional field is handed to
// a function that is given the pointer, never branched on here.

import (
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// BookOf is the book a bundle says, with the rules in the bundle's order. The
// parent's source is not in a bundle (its extends names the rulebook, version
// and content hash alone), so Identity.Extends has none. It carries no
// history, terms or proofs, and its bindings are left to the caller.
func BookOf(doc mc.BundleDocument) model.Book {
	return model.Book{
		Identity: model.RulebookIdentity{
			Name: string(doc.Identity.Name), Version: string(doc.Identity.Version), Kind: model.IdentityKind(doc.Identity.Kind),
			DocsURL: urlText(doc.Identity.DocsURL), ExplorerURL: urlText(doc.Identity.ExplorerURL),
			Tested:  testedOf(&doc.TestedSet),
			Extends: extendsOf(doc.Identity.Extends),
		},
		Rules:      mapped(doc.Rules, ruleRead),
		Exclusions: mapped(doc.Exclusions, exclusionRead),
		Structure:  structureRead(doc.Structure),
	}
}

// urlText is the url u names, or "" for none.
func urlText(u *mc.URL) string {
	if u == nil {
		return ""
	}
	return string(*u)
}

func extendsOf(e *mc.RulebookExtends) *model.Extends {
	if e == nil {
		return nil
	}
	return &model.Extends{Rulebook: string(e.Rulebook), Version: string(e.Version), ContentHash: model.Digest(e.ContentHash)}
}

func ruleRead(r mc.Rule) model.Rule {
	return model.Rule{
		ID: model.RuleID(r.ID), Statement: string(r.Statement), Strength: model.Strength(r.Strength), Status: model.Status(r.Status), Origin: model.Origin(r.Origin),
		Aliases: mapped(r.Aliases, func(a mc.ID) model.RuleID { return model.RuleID(a) }),
		Scope:   scopeRead(r.Scope),
	}
}

func scopeRead(s *mc.RuleScope) *model.RuleScope {
	if s == nil {
		return nil
	}
	return &model.RuleScope{
		Parts: mapped(s.Parts, func(v mc.Slug) string { return string(v) }),
		Paths: mapped(s.Paths, func(v mc.Text) string { return string(v) }),
		Kinds: mapped(s.Kinds, func(v mc.Slug) string { return string(v) }),
	}
}

func exclusionRead(x mc.Exclusion) model.Exclusion {
	return model.Exclusion{
		Overlay: string(x.Overlay), Rule: model.RuleID(x.Rule), Number: x.Number, Decision: string(x.Decision), Who: string(x.Who), When: string(x.When),
		Lifted: liftedRead(x.Lifted),
	}
}

func liftedRead(l *mc.ExclusionLifted) *model.Lifted {
	if l == nil {
		return nil
	}
	return &model.Lifted{Decision: string(l.Decision), Who: string(l.Who), When: string(l.When)}
}

// placed is a part copied with the slug of the layer the bundle puts it in.
type placed struct {
	layer string
	part  model.Part
}

// structureRead copies the layers, the kinds and the parts, each part with its
// layer's slug, and then sets each part under its layer by the copied slug: the
// copy reads no layer, so only the copies are compared.
func structureRead(s mc.Structure) model.Structure {
	all := mapped(s.Parts, func(p mc.StructureParts) placed {
		return placed{layer: string(p.Layer), part: model.Part{Slug: string(p.Slug), Name: string(p.Name)}}
	})
	return model.Structure{
		Layers: mapped(s.Layers, func(l mc.StructureLayers) model.Layer {
			return model.Layer{Slug: string(l.Slug), Name: string(l.Name), Parts: partsIn(string(l.Slug), all)}
		}),
		Kinds: mapped(s.Kinds, func(k mc.StructureKinds) model.ProgramKind {
			return model.ProgramKind{Slug: string(k.Slug), Name: string(k.Name)}
		}),
	}
}

// partsIn is the parts copied in the layer, in the bundle's order.
func partsIn(layer string, all []placed) []model.Part {
	var out []model.Part
	for _, p := range all {
		if p.layer == layer {
			out = append(out, p.part)
		}
	}
	return out
}
