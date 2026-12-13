package contract

// A bundle read into the model's types: the copy a release's bundle gives
// explain and tools, in place of its YAML. It only copies, field by field, and
// decides nothing: a list is mapped whole, and an optional field is handed to
// a function that is given the pointer, never branched on here.

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// BookOf is the book a bundle says, with the rules in the bundle's order. The
// parent's source is not in a bundle (its extends names the rulebook, version
// and content hash alone), so Identity.Extends has none. It carries no
// history, terms or proofs, and its bindings are left to the caller. It
// carries what a release is compared with the one before it by: each rule's
// reasoning, replacement and exemptions, and the translations of the rules
// and terms.
func BookOf(doc mc.BundleDocument) model.Book {
	return model.Book{
		Translations: translationsRead(doc),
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
	out := model.Rule{
		ID: model.RuleID(r.ID), Statement: string(r.Statement), Strength: model.Strength(r.Strength), Status: model.Status(r.Status), Origin: model.Origin(r.Origin),
		Aliases:    mapped(r.Aliases, func(a mc.ID) model.RuleID { return model.RuleID(a) }),
		Scope:      scopeRead(r.Scope),
		Exemptions: mapped(r.Exemptions, exemptionOf),
	}
	out.ReplacedBy = model.RuleID(textOf(r.ReplacedBy))
	// The reasoning is always copied, empty when the bundle gives none: a
	// release is compared with a missing reasoning as with an empty one.
	out.Reasoning = &model.Reasoning{
		Definition: string(r.Reasoning),
		Pros:       mapped(r.Pros, func(v mc.Text) string { return string(v) }),
		Cons:       mapped(r.Cons, func(v mc.Text) string { return string(v) }),
		Decision:   textOf(r.ReasoningDecision),
	}
	return out
}

// textOf is the text p points at, "" for none.
func textOf[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

// TrialShippedOf is the releases that shipped each rule of doc on trial, by
// its id, as the bundle lists them: a copy the next release carries forward,
// read by no decision. A rule shipped on trial by none is not listed.
func TrialShippedOf(doc mc.BundleDocument) map[model.RuleID][]string {
	out := map[model.RuleID][]string{}
	for _, r := range doc.Rules {
		names := mapped(r.TrialShipped, func(v mc.Semver) string { return string(v) })
		if names != nil {
			out[model.RuleID(r.ID)] = names
		}
	}
	return out
}

// exemptionOf is the exemption a bundle lists for one path or one kind: the
// bundle lists each of an exemption's paths and kinds on its own, so the
// copy holds the one it lists, and an empty one holds none.
func exemptionOf(e mc.RuleExemptions) model.Exemption {
	return model.Exemption{Reason: string(e.Reason), Paths: oneName(string(e.Path)), Kinds: oneName(textOf(e.Kind))}
}

// oneName is the one-name list of v, nil for the empty name.
func oneName(v string) []string {
	return slices.DeleteFunc([]string{v}, func(s string) bool { return s == "" })
}

// translationsRead are the translations the bundle carries on its rules and
// terms, as the book names them: the entity as kind and key, and the field as
// the book writes it, the inverse of translatedFields.
func translationsRead(doc mc.BundleDocument) []model.Translation {
	byContract := map[string]string{}
	for book, c := range translatedFields() {
		byContract[c] = book
	}
	var out []model.Translation
	add := func(kind string, ts []mc.Translation) {
		for _, t := range ts {
			out = append(out, model.Translation{Entity: kind + ":" + string(t.Entity), Field: bookField(byContract, string(t.Field)), Language: string(t.Language),
				Text: string(t.Text), Hash: model.Digest(t.AuthoritativeHash)})
		}
	}
	add("rule", slices.Concat(mapped(doc.Rules, func(r mc.Rule) []mc.Translation { return r.Translations })...))
	add("term", slices.Concat(mapped(doc.Terms, func(t mc.Term) []mc.Translation { return t.Translations })...))
	return out
}

// bookField is the field as the book writes it, the contract's own name for it
// when the book has none.
func bookField(byContract map[string]string, field string) string {
	if book, ok := byContract[field]; ok && book != "" {
		return book
	}
	return field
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
