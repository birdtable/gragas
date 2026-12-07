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
	if r.ReplacedBy != nil {
		out.ReplacedBy = model.RuleID(*r.ReplacedBy)
	}
	if r.Reasoning != "" || r.ReasoningDecision != nil || len(r.Pros) > 0 || len(r.Cons) > 0 {
		x := &model.Reasoning{
			Definition: string(r.Reasoning),
			Pros:       mapped(r.Pros, func(v mc.Text) string { return string(v) }),
			Cons:       mapped(r.Cons, func(v mc.Text) string { return string(v) }),
		}
		if r.ReasoningDecision != nil {
			x.Decision = string(*r.ReasoningDecision)
		}
		out.Reasoning = x
	}
	return out
}

// exemptionOf is the exemption a bundle lists for one path or one kind: the
// bundle lists each of an exemption's paths and kinds on its own.
func exemptionOf(e mc.RuleExemptions) model.Exemption {
	out := model.Exemption{Reason: string(e.Reason)}
	if e.Path != "" {
		out.Paths = []string{string(e.Path)}
	}
	if e.Kind != nil {
		out.Kinds = []string{string(*e.Kind)}
	}
	return out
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
			field := byContract[string(t.Field)]
			if field == "" {
				field = string(t.Field)
			}
			out = append(out, model.Translation{Entity: kind + ":" + string(t.Entity), Field: field, Language: string(t.Language),
				Text: string(t.Text), Hash: model.Digest(t.AuthoritativeHash)})
		}
	}
	for _, r := range doc.Rules {
		add("rule", r.Translations)
	}
	for _, t := range doc.Terms {
		add("term", t.Translations)
	}
	return out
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
