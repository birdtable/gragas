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
// parent's source is in a bundle only when it is portable (PortableSource),
// so Identity.Extends may have none. It carries no history or proofs, and its bindings are left to the caller. It carries what
// a release is compared with the one before it by, each rule's reasoning,
// replacement and exemptions, and what a command in a project judges by: the
// terms, the decisions, and each rule's zero-by, pairs and relations. A
// decision's cited binding names its entry alone, as the bundle does, so no
// such decision names the side that wins a conflict.
func BookOf(doc mc.BundleDocument) model.Book {
	return model.Book{
		Identity: model.RulebookIdentity{
			Name: string(doc.Identity.Name), Version: string(doc.Identity.Version), Kind: model.IdentityKind(doc.Identity.Kind),
			DocsURL: urlText(doc.Identity.DocsURL), ExplorerURL: urlText(doc.Identity.ExplorerURL),
			DocsProfile: slugText(doc.Identity.DocsProfile),
			Tested:      testedOf(&doc.TestedSet),
			Extends:     extendsOf(doc.Identity.Extends),
			Settings:    settingsOf(doc.Identity.Settings),

			HandWrittenPresets: mapped(doc.Identity.HandWrittenPresets, func(v mc.Slug) string { return string(v) }),
		},
		Rules:      mapped(doc.Rules, ruleRead),
		Exclusions: mapped(doc.Exclusions, exclusionRead),
		Structure:  structureRead(doc.Structure),
		Terms:      mapped(doc.Terms, termRead),
		Decisions:  mapped(doc.Decisions, decisionRead),
	}
}

// settingsOf are the settings of the authored ones the bundle carries, nil for
// none.
func settingsOf(s *mc.RulebookSettings) *model.AuthoredSettings {
	if s == nil {
		return nil
	}
	n := countOf(s.AgentsMaxFileBytes)
	if n == 0 {
		return nil
	}
	return &model.AuthoredSettings{AgentsMaxFileBytes: n}
}

// countOf is the count n holds, or 0 for none: the schema takes 1 and more.
func countOf(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

// urlText is the url u names, or "" for none.
func urlText(u *mc.URL) string {
	if u == nil {
		return ""
	}
	return string(*u)
}

// slugText is the name s holds, or "" for none.
func slugText(s *mc.Slug) string {
	if s == nil {
		return ""
	}
	return string(*s)
}

func extendsOf(e *mc.RulebookExtends) *model.Extends {
	if e == nil {
		return nil
	}
	// the bundle is another party's file, and git also takes a path, so only an
	// address a release may carry is read; any other is none
	source, refused := string(e.Source), false
	if source != "" && !model.PortableSource(source) {
		source, refused = "", true
	}
	// the parent's name is any text there: one spelled as an address with a login
	// in it is said nowhere, and no release is looked for by it
	name := string(e.Rulebook)
	if model.SecretFault(name) != "" {
		name = "(its name is not shown)"
	}
	return &model.Extends{Rulebook: name, Version: string(e.Version), Source: source, SourceRefused: refused, ContentHash: model.Digest(e.ContentHash)}
}

func ruleRead(r mc.Rule) model.Rule {
	out := model.Rule{
		ID: model.RuleID(r.ID), Statement: string(r.Statement), Strength: model.Strength(r.Strength), Status: model.Status(r.Status), Origin: model.Origin(r.Origin),
		Aliases:    mapped(r.Aliases, func(a mc.ID) model.RuleID { return model.RuleID(a) }),
		Scope:      scopeRead(r.Scope),
		Exemptions: mapped(r.Exemptions, exemptionOf),
		ZeroBy:     textOf(r.ZeroBy),
		Pairs:      mapped(r.Pairs, pairRead),
		Relations:  relationsRead(r.Relations),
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

func termRead(t mc.Term) model.Term {
	return model.Term{Slug: string(t.Slug), Definition: string(t.Definition), Literal: string(t.Literal), Status: model.Status(textOf(t.Status))}
}

func decisionRead(d mc.Decision) model.Decision {
	return model.Decision{
		Slug: string(d.Slug), Title: string(d.Title), Text: string(d.Text), Who: string(d.Who), Date: string(d.Date),
		Rejected:   mapped(d.Rejected, func(v mc.Text) string { return string(v) }),
		Cites:      citesRead(d.Cites),
		Supersedes: textOf(d.Supersedes), SupersededBy: textOf(d.SupersededBy),
	}
}

func citesRead(c *mc.DecisionCites) *model.Cites {
	if c == nil {
		return nil
	}
	return &model.Cites{
		Sources:  mapped(c.Sources, func(v mc.Slug) string { return string(v) }),
		Rules:    mapped(c.Rules, func(v mc.ID) model.RuleID { return model.RuleID(v) }),
		Bindings: mapped(c.Bindings, func(v mc.Text) string { return string(v) }),
	}
}

func pairRead(p mc.RulePairs) model.Pair {
	return model.Pair{Number: p.Number, Target: model.TargetType(p.TargetType)}
}

// relationsRead is the relations a bundle lists, nil for none. The bundle
// writes relates and depends as one kind, so both read back as relates.
func relationsRead(in []mc.RuleRelations) *model.Relations {
	if len(in) == 0 {
		return nil
	}
	of := func(kind mc.RuleRelationsKind) []model.RuleID {
		var out []model.RuleID
		for _, x := range in {
			if x.Kind == kind {
				out = append(out, model.RuleID(x.Rule))
			}
		}
		return out
	}
	return &model.Relations{
		Relates:   of(mc.RuleRelationsKindSeeAlso),
		Conflicts: of(mc.RuleRelationsKindConflictsWith),
		Covers:    of(mc.RuleRelationsKindRefines),
	}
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

func scopeRead(s *mc.RuleScope) *model.RuleScope {
	if s == nil {
		return nil
	}
	return &model.RuleScope{
		Parts: mapped(s.Parts, func(v mc.Slug) string { return string(v) }),
		Paths: mapped(s.Paths, func(v mc.Path) string { return string(v) }),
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
