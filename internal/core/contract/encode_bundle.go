package contract

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// EncodeBundle is the canonical bytes of a bundle (docs/spec.md 16.9), held
// to the schema of the contract this engine writes before they are returned.
// A bundle with a gap, a field whose input is not built yet, is refused,
// naming each gap, and so is one with a value the contract has no place for,
// naming each: the writer leaves nothing out on its own. The same bundle is
// always the same bytes, so two builds of one tree from two folders are one
// bundle. Nothing in it is a path of this machine, a clock reading but the
// release's date, or a signature: the content hash is computed over the
// digests.txt beside it, which lists it.
func EncodeBundle(b model.Bundle, s Schemas) ([]byte, error) {
	if len(b.Refusals) > 0 {
		why := make([]string, 0, len(b.Refusals))
		for _, r := range b.Refusals {
			why = append(why, r.Subject+": "+r.Why)
		}
		return nil, &Refused{Kind: Bundle, Why: "the release is refused: " + strings.Join(why, "; ")}
	}
	if why := openGaps(b); len(why) > 0 {
		return nil, &Refused{Kind: Bundle, Why: "it has a field whose input is not built yet: " + strings.Join(why, "; ")}
	}
	return encodeBundle(b, s)
}

// BundleUnwritten are the fields of 16.9 the writer has no input for yet, in
// the bundle's order. A model.Bundle holds no value for any of them, so the
// writer refuses while one is listed, whatever gaps the bundle names. A field
// leaves this list in the change that builds its input, as it leaves
// release.Gaps.
func BundleUnwritten() []string {
	// none: the bump, the changelog and the rule maps were the last, and are
	// derived from the inputs the caller hands in
	return nil
}

// openGaps names each open gap of a bundle: each gap it names, with why, then
// each field of BundleUnwritten it does not name, unless the bundle says its
// bump, changelog and rule maps were derived. A bundle built with no gaps is
// refused just as one assembled with them: the writer does not take the
// caller's word that none is open.
func openGaps(b model.Bundle) []string {
	gaps := b.Gaps
	why := make([]string, 0, len(gaps))
	for _, g := range gaps {
		why = append(why, g.Field+" ("+g.Why+")")
	}
	for _, f := range BundleUnwritten() {
		if b.Derived {
			break
		}
		if !slices.ContainsFunc(gaps, func(g model.BundleGap) bool { return g.Field == f }) {
			why = append(why, f+" (the writer has no input for it)")
		}
	}
	return why
}

// encodeBundle is EncodeBundle past its gaps.
func encodeBundle(b model.Bundle, s Schemas) ([]byte, error) {
	doc, err := bundleDocOf(b)
	if err != nil {
		return nil, err
	}
	out, err := Encode(Bundle, doc)
	if err != nil {
		return nil, fmt.Errorf("encode the bundle: %w", err)
	}
	_, _, findings, err := read(Bundle, out, s)
	switch {
	case err != nil:
		return nil, err
	case len(findings) > 0:
		return nil, &Refused{Kind: Bundle, Why: "the bundle it would write fails its contract", Findings: findings}
	}
	return out, nil
}

// BundleDoc is the document of b's assembled fields, gaps or none, unchecked
// against the schema: what the assembled fields are in the contract's shape,
// which a test compares field by field while a gap is still open. A value of
// b the contract has no place for is refused, naming each. It writes no
// bytes: EncodeBundle is the one writer of a bundle.
func BundleDoc(b model.Bundle) (mc.BundleDocument, error) {
	return bundleDocOf(b)
}

// bundleDocOf is the bundle document of b, or a refusal naming each value of b
// the contract has no place for.
func bundleDocOf(b model.Bundle) (mc.BundleDocument, error) {
	w := &bundleWriter{b: b}
	id := b.Book.Identity
	doc := mc.BundleDocument{
		Contract: mc.Contract(b.Contract),
		Format:   id.Format,
		Versions: mc.Versions{Contract: mc.Contract(b.Contract), Engine: mc.Semver(b.Engine)},
		Release: mc.Release{
			Version:     mc.Semver(b.Release.Version),
			Date:        mc.Date(b.Release.Date),
			ReleaseNote: mc.TextOrEmpty(b.Release.Note),
			TestedSet:   testedSetOf(id.Tested),
			Format:      id.Format,
			Contract:    mc.Contract(b.Contract),
		},
		Released:   b.Released,
		Identity:   identityOf(id),
		Structure:  structureOf(b.Book.Structure, b.Guides),
		Terms:      listed(w.terms()),
		Rules:      listed(w.rules()),
		Exclusions: mapped(b.Book.Exclusions, exclusionOf),
		Bindings:   listed(w.bindings()),
		ProofGrid:  listed(mapped(b.Grid.Cells, resultOf)),
		Coverage:   coverageOf(b.Coverage, b.Book.Rules),
		Conflicts:  w.conflicts(),
		Decisions:  listed(w.decisions()),
		Sources:    listed(w.sources()),
		History:    listed(mapped(b.Book.History, historyOf)),
		Changelog:  []mc.ChangelogEntry{},
		// the adapters used, as 16.9 names the field
		AdaptersUsed: listed(mapped(b.Adapters, adapterOf)),
		// each checker code artifact by digest, a parent's or an import's
		// by reference, with its publisher, tests and reviews
		CheckerCode: mapped(b.Code, checkerCodeOf),
		// each preset by its tool's name and its digest, under the
		// presets' licence identity gives; a generated preset is the
		// whole of what the tool is given and extends no other rulebook's
		Presets: listed(mapped(b.Presets, func(x model.BundlePreset) mc.Preset {
			return mc.Preset{
				Tool: mc.Text(x.Tool), Name: mc.Slug(x.Tool), Release: mc.Semver(b.Release.Version),
				Digest: mc.Digest(x.Digest), Entries: x.Entries, Licence: mc.TextOrEmpty(id.Licences.Presets),
			}
		})),
		// the engine renders nothing a release ships until export writes
		// renderings, so the manifest lists none
		RenderingManifest: []mc.RenderingManifest{},
	}
	// the release's assets are the files a project imports from it, each
	// accepted by its digest: its presets
	doc.Release.Assets = listed(mapped(b.Presets, func(x model.BundlePreset) mc.ReleaseAssets {
		return mc.ReleaseAssets{Path: mc.Text(x.Path), Digest: mc.Digest(x.Digest)}
	}))
	doc.Release.CheckerCode = mapped(b.Code, func(c model.CheckerRecord) mc.ReleaseCheckerCode {
		return mc.ReleaseCheckerCode{Name: mc.Slug(c.Name), Publisher: mc.Text(c.Publisher), Digest: mc.Digest(c.Digest)}
	})
	// the tested set is identity's (16.1), which the release fixes from
	// prove's proposal at its yes
	if id.Tested != nil {
		doc.TestedSet = *testedSetOf(id.Tested)
	}
	if b.Derived {
		w.derived(&doc)
	}
	// the seven numbers, once for the bundle and once on the release
	if h := w.health(); h != nil {
		doc.Health = *h
		doc.Release.Health = h
	}
	w.unplaced()
	if len(w.refused) > 0 {
		return mc.BundleDocument{}, &Refused{Kind: Bundle, Why: "the contract has no place for " + strings.Join(w.refused, "; ")}
	}
	return doc, nil
}

// bundleWriter writes the parts of a bundle that read more than one of its
// fields, and keeps what it could not place, so every refusal is named.
type bundleWriter struct {
	b       model.Bundle
	placed  map[int]bool
	refused []string
}

func (w *bundleWriter) refuse(format string, a ...any) {
	w.refused = append(w.refused, fmt.Sprintf(format, a...))
}

// derived places the bump, the changelog and the rule maps. A first release
// has no bump, and the contract has no place for none: it is refused.
func (w *bundleWriter) derived(doc *mc.BundleDocument) {
	b := w.b
	if b.Bump == "" {
		w.refuse("the release's bump, which the bundle holds none of")
	}
	doc.Release.Bump = mc.ReleaseBump(b.Bump)
	date, bump := mc.Date(b.Changelog.Date), mc.Bump(b.Bump)
	doc.Changelog = []mc.ChangelogEntry{}
	for _, e := range b.Changelog.Entries {
		x := mc.ChangelogEntry{
			Release: mc.Semver(e.Release), Entity: mc.Text(e.Entity), Change: mc.ChangelogEntryChange(e.Change),
			Sentence: mc.TextOrEmpty(e.Sentence), ConsumerAction: mc.TextOrEmpty(e.ConsumerAction), Remedy: mc.TextOrEmpty(e.Remedy),
		}
		if b.Bump != "" {
			x.Bump = &bump
		}
		if b.Changelog.Date != "" {
			x.Date = &date
		}
		if e.Diff != "" {
			u := mc.URL(e.Diff)
			x.Diff = &u
		}
		doc.Changelog = append(doc.Changelog, x)
	}
	for _, m := range b.RuleMaps {
		rm := mc.RuleMap{Rulebook: mc.Text(m.Toward), Rows: []mc.RuleMapRows{}}
		for _, r := range m.Rows {
			row := mc.RuleMapRows{Mark: mc.Mark(r.Mark)}
			if r.Left != "" {
				l := mc.ID(r.Left)
				row.Left = &l
			}
			if r.Arrived != "" {
				a := mc.ID(r.Arrived)
				row.Arrived = &a
			}
			if r.Reason != "" {
				re := mc.Reason(r.Reason)
				row.Reason = &re
			}
			rm.Rows = append(rm.Rows, row)
		}
		doc.RuleMap = append(doc.RuleMap, rm)
	}
}

// health is the seven numbers in the contract's shape. A number with no value
// has no place in it: it is refused, naming the number and its reason, and
// never written as 0.
func (w *bundleWriter) health() *mc.Health {
	if len(w.b.Health) == 0 {
		w.refuse("the health numbers, of which the bundle holds none")
		return nil
	}
	h := &mc.Health{}
	for _, n := range w.b.Health {
		if n.Value == nil {
			w.refuse("the health number %s, which has no value (%s)", n.Name, n.Reason)
			continue
		}
		h.Numbers = append(h.Numbers, mc.HealthNumbers{Name: mc.Slug(n.Name), Value: *n.Value})
	}
	return h
}

// translationsOf are the translations of entity, a kind and a key as the book
// names it ("rule:go.errors.1"), in the book's order, each marked placed.
func (w *bundleWriter) translationsOf(entity string) []mc.Translation {
	var out []mc.Translation
	for i, t := range w.b.Translations {
		if t.Entity != entity {
			continue
		}
		if w.placed == nil {
			w.placed = map[int]bool{}
		}
		w.placed[i] = true
		field, ok := translatedFields()[t.Field]
		if !ok {
			w.refuse("the translation of %s %s into %s: contract %s has no field for it", t.Entity, t.Field, t.Language, w.b.Contract)
			continue
		}
		_, key, _ := strings.Cut(t.Entity, ":")
		out = append(out, mc.Translation{
			Entity:            mc.Text(key),
			Field:             mc.Slug(field),
			Language:          mc.Language(t.Language),
			Text:              mc.Text(t.Text),
			AuthoritativeHash: mc.Digest(t.Hash),
			Stale:             t.Stale,
		})
	}
	return out
}

// unplaced refuses each translation no entity of the bundle carries: a
// translation of a decision or a source, which contract 1.4 has no list for,
// or of an entity the book does not hold.
func (w *bundleWriter) unplaced() {
	for i, t := range w.b.Translations {
		if !w.placed[i] {
			w.refuse("the translation of %s %s into %s: the bundle carries no translations of it", t.Entity, t.Field, t.Language)
		}
	}
}

// translatedFields are the translatable fields the contract has a field for,
// by the book's name of the field: the reasoning's definition is the rule's
// reasoning. A list item's translation, as reasoning.pros[2], has none.
func translatedFields() map[string]string {
	return map[string]string{
		"statement":            "statement",
		"reasoning.definition": "reasoning",
		"definition":           "definition",
	}
}

func (w *bundleWriter) terms() []mc.Term {
	var out []mc.Term
	for _, t := range w.b.Book.Terms {
		out = append(out, mc.Term{
			Slug:         mc.Slug(t.Slug),
			Definition:   mc.Text(t.Definition),
			Literal:      mc.TextOrEmpty(t.Literal),
			Translations: w.translationsOf("term:" + t.Slug),
		})
	}
	return out
}

// byID is the book's rules in the order of their ids: the bundle lists a rule
// where its id sorts, so moving a rule from one file to another, or from a
// rules file into a guide, does not move it in the bundle.
func (w *bundleWriter) byID() []model.Rule {
	out := slices.Clone(w.b.Book.Rules)
	slices.SortStableFunc(out, func(a, b model.Rule) int { return canon.Compare(string(a.ID), string(b.ID)) })
	return out
}

func (w *bundleWriter) rules() []mc.Rule {
	held := map[model.RuleID]model.Held{}
	for _, h := range w.b.Held {
		held[h.Rule] = h
	}
	var out []mc.Rule
	for _, r := range w.byID() {
		h, ok := held[r.ID]
		if !ok {
			w.refuse("rule %s: it has no standing", r.ID)
		}
		out = append(out, w.rule(r, h))
	}
	return out
}

func (w *bundleWriter) rule(r model.Rule, h model.Held) mc.Rule {
	w.exemptionsHeld(r)
	out := mc.Rule{
		ID:           mc.ID(r.ID),
		Aliases:      mapped(r.Aliases, func(a model.RuleID) mc.ID { return mc.ID(a) }),
		Statement:    mc.Text(r.Statement),
		Strength:     mc.Strength(r.Strength),
		Status:       mc.Status(r.Status),
		Standing:     mc.Standing(h.Standing),
		Marks:        mapped(h.Marks, func(m model.Mark) mc.StandingMark { return mc.StandingMark(m) }),
		Exemptions:   exemptionsOf(r.Exemptions),
		Pairs:        mapped(r.Pairs, pairOf),
		Owner:        mc.TextOrEmpty(r.Owner),
		ReviewBy:     dateOrNil(r.ReviewBy),
		ZeroBy:       dateOrNil(r.ZeroBy),
		Relations:    relationsOf(r.Relations),
		Origin:       mc.Origin(r.Origin),
		Sources:      citedOf(r.Sources),
		Bindings:     mapped(r.Bindings, func(x model.Binding) mc.Text { return entryText(x.Tool, x.Key) }),
		Translations: w.translationsOf("rule:" + string(r.ID)),
		Anchor:       mc.TextOrEmpty(w.b.Book.Anchors[r.ID]),
		TrialShipped: mapped(w.b.TrialShipped[r.ID], func(v string) mc.Semver { return mc.Semver(v) }),
	}
	if s := r.Scope; s != nil {
		out.Scope = &mc.RuleScope{
			Parts: mapped(s.Parts, func(v string) mc.Slug { return mc.Slug(v) }),
			Paths: mapped(s.Paths, func(v string) mc.Text { return mc.Text(v) }),
			Kinds: mapped(s.Kinds, func(v string) mc.Slug { return mc.Slug(v) }),
		}
	}
	if x := r.Reasoning; x != nil {
		out.Reasoning = mc.TextOrEmpty(x.Definition)
		out.ReasoningDecision = slugOrNil(x.Decision)
		out.Pros = mapped(x.Pros, func(v string) mc.Text { return mc.Text(v) })
		out.Cons = mapped(x.Cons, func(v string) mc.Text { return mc.Text(v) })
	}
	if r.ReplacedBy != "" {
		id := mc.ID(r.ReplacedBy)
		out.ReplacedBy = &id
	}
	return out
}

// adapterOf is the plugin a tool is served by, as the bundle lists it. A
// plugin's manifest states no waiver syntax, so none is written.
func adapterOf(a model.BundleAdapter) mc.BundleDocumentAdaptersUsed {
	return mc.BundleDocumentAdaptersUsed{Tool: mc.Text(a.Tool), AdapterVersion: mc.Text(a.Version)}
}

// pairOf is a rule's pair by its number and target. Its good and bad texts
// stay in the release tree, listed by digest in digests.txt, so the bundle
// writes them absent: the contract reads that as a bundle that does not carry
// the pair's text.
func pairOf(p model.Pair) mc.RulePairs {
	return mc.RulePairs{Number: p.Number, TargetType: mc.TargetType(p.Target)}
}

// exemptionsHeld refuses an exemption of both paths and kinds. It exempts where
// a path and a kind hold together, the contract lists each path and each kind
// on its own, and a reader takes that as either: the bundle would say a wider
// exemption than the rule has, and the release diff could not see the change.
func (w *bundleWriter) exemptionsHeld(r model.Rule) {
	for _, e := range r.Exemptions {
		if len(e.Paths) > 0 && len(e.Kinds) > 0 {
			w.refuse("rule %s: an exemption of both paths and kinds, which the contract lists as either; write one exemption for the paths and one for the kinds", r.ID)
		}
	}
}

// exemptionsOf is one contract exemption for each path and each kind of each
// exemption, every one with its exemption's reason.
func exemptionsOf(in []model.Exemption) []mc.RuleExemptions {
	var out []mc.RuleExemptions
	for _, e := range in {
		for _, p := range e.Paths {
			out = append(out, mc.RuleExemptions{Path: mc.TextOrEmpty(p), Reason: mc.Reason(e.Reason)})
		}
		for _, k := range e.Kinds {
			out = append(out, mc.RuleExemptions{Kind: slugOrNil(k), Reason: mc.Reason(e.Reason)})
		}
	}
	return out
}

// relationsOf is a rule's relations as the contract's kinds name them, in
// the format's order: relates and depends are see-also, conflicts is
// conflicts-with, and covers is refines.
func relationsOf(r *model.Relations) []mc.RuleRelations {
	if r == nil {
		return nil
	}
	var out []mc.RuleRelations
	add := func(kind mc.RuleRelationsKind, ids []model.RuleID) {
		for _, id := range ids {
			out = append(out, mc.RuleRelations{Kind: kind, Rule: mc.ID(id)})
		}
	}
	add(mc.RuleRelationsKindSeeAlso, r.Relates)
	add(mc.RuleRelationsKindConflictsWith, r.Conflicts)
	add(mc.RuleRelationsKindSeeAlso, r.Depends)
	add(mc.RuleRelationsKindRefines, r.Covers)
	return out
}

// citedOf is the slug of each source a rule cites, once each, in the order
// first cited.
func citedOf(in []model.Citation) []mc.Slug {
	var out []mc.Slug
	for _, c := range in {
		if s := mc.Slug(c.Ref); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// entryText is a tool's entry as the bundle names it wherever no rule is
// meant: tool/key, as a rule's bindings, the coverage and a decision's cites
// write it.
func entryText(tool, key string) mc.Text {
	return mc.Text(tool + "/" + key)
}

// bindings are every binding of every rule, in the order of the rules' ids
// and of each rule's bindings, each with its proof summary where the grid has
// one.
func (w *bundleWriter) bindings() []mc.Binding {
	var out []mc.Binding
	for _, r := range w.byID() {
		for _, x := range r.Bindings {
			out = append(out, w.binding(r.ID, x))
		}
	}
	return out
}

// binding is rule's binding x with its proof summary where the grid has one.
// A value or an option the contract cannot hold is refused by name, never
// dropped.
func (w *bundleWriter) binding(rule model.RuleID, x model.Binding) mc.Binding {
	v, err := valueOf(x.Value)
	if err != nil {
		w.refuse("rule %s binding %s/%s: its value: %v", rule, x.Tool, x.Key, err)
	}
	b := mc.Binding{
		Rule:       mc.ID(rule),
		Tool:       mc.Text(x.Tool),
		Key:        mc.Text(x.Key),
		TargetType: mc.TargetType(x.Target),
		Value:      v,
		Severity:   mc.BindingSeverity(x.Severity),
		Rung:       mc.Rung(x.Rung),
		RunPoint:   mc.RunPoint(x.RunPoint),
		Remedy:     mc.TextOrEmpty(x.Remedy),
		PairPath:   mc.TextOrEmpty(x.PairPath),
		Checker:    slugOrNil(x.Checker),
	}
	if len(x.Options) > 0 {
		o, err := objectOf(x.Options)
		if err != nil {
			w.refuse("rule %s binding %s/%s: its options: %v", rule, x.Tool, x.Key, err)
		}
		b.Options = o
	}
	if x.Reason != "" {
		r := mc.Text(x.Reason)
		b.Reason = &r
	}
	if x.Pair != 0 {
		n := x.Pair
		b.Pair = &n
	}
	if x.Tightens != "" {
		id := mc.ID(x.Tightens)
		b.Tightens = &id
	}
	if c, ok := w.b.Proofs[x.Ref(rule)]; ok {
		p := resultOf(c)
		b.Proof = &p
	}
	return b
}

// conflicts are the findings of the open entry conflicts, each as the
// contract's finding of kind conflict. A finding of another kind has no place
// in the list and is refused.
func (w *bundleWriter) conflicts() []mc.Finding {
	var out []mc.Finding
	for _, f := range w.b.Conflicts {
		if f.Kind != model.GateConflict {
			w.refuse("a finding of kind %q in the conflicts", f.Kind)
			continue
		}
		out = append(out, mc.Finding{
			Kind:     "conflict",
			Entity:   mc.Text(f.Entity),
			Location: mc.TextOrEmpty(f.File),
			Message:  mc.Text(f.Msg),
			Fix:      mc.TextOrEmpty(f.Fix),
			Rule:     idOrNil(f.Rule),
		})
	}
	return out
}

func identityOf(id model.RulebookIdentity) mc.Rulebook {
	out := mc.Rulebook{
		Name:     mc.Slug(id.Name),
		Version:  mc.Semver(id.Version),
		Kind:     mc.RulebookKind(id.Kind),
		Licences: mc.RulebookLicences{Rules: mc.Text(id.Licences.Rules), CheckerCode: mc.TextOrEmpty(id.Licences.CheckerCode), Presets: mc.TextOrEmpty(id.Licences.Presets)},
		Language: mc.Language(id.Language),
		Owners:   mapped(id.Owners, func(v string) mc.Text { return mc.Text(v) }),
		Governance: mc.RulebookGovernance{
			Contribution:     mc.RulebookGovernanceContribution(id.Governance.Contribution),
			DecisionRequired: id.Governance.DecisionRequired,
			TrialReleases:    id.Governance.TrialReleases,
			ReviewDays:       id.Governance.ReviewDays,
		},
		Format: id.Format,
	}
	if id.DocsURL != "" {
		u := mc.URL(id.DocsURL)
		out.DocsURL = &u
	}
	if id.ExplorerURL != "" {
		u := mc.URL(id.ExplorerURL)
		out.ExplorerURL = &u
	}
	if e := id.Extends; e != nil {
		out.Extends = &mc.RulebookExtends{Rulebook: mc.Text(e.Rulebook), Version: mc.Semver(e.Version), ContentHash: mc.ContentHashOrEmpty(e.ContentHash)}
	}
	out.Imports = mapped(id.Imports, func(i model.Import) mc.RulebookImports {
		return mc.RulebookImports{
			Rulebook:    mc.Text(i.Rulebook),
			Version:     mc.Semver(i.Version),
			Parts:       mapped(i.Parts, func(v string) mc.Slug { return mc.Slug(v) }),
			ContentHash: mc.ContentHashOrEmpty(i.ContentHash),
		}
	})
	return out
}

// structureOf is the structure flattened as the contract holds it: each
// layer, each part with its layer, and each concern of a part, numbered from
// 1 in the order the structure gives them.
func structureOf(s model.Structure, guides map[string]string) mc.Structure {
	out := mc.Structure{Layers: []mc.StructureLayers{}, Parts: []mc.StructureParts{}, Kinds: []mc.StructureKinds{}}
	for i, l := range s.Layers {
		out.Layers = append(out.Layers, mc.StructureLayers{Slug: mc.Slug(l.Slug), Name: mc.Text(l.Name), Order: i + 1})
		for j, p := range l.Parts {
			part := mc.StructureParts{
				Slug:    mc.Slug(p.Slug),
				Name:    mc.Text(p.Name),
				Layer:   mc.Slug(l.Slug),
				Order:   j + 1,
				Guide:   mc.TextOrEmpty(guides[p.Slug]),
				Owners:  mapped(p.Owners, func(v string) mc.Text { return mc.Text(v) }),
				Aliases: mapped(p.Aliases, func(v string) mc.Slug { return mc.Slug(v) }),
			}
			for k, c := range p.Concerns {
				part.Concerns = append(part.Concerns, mc.StructurePartsConcerns{Slug: mc.Slug(c.Slug), Name: mc.Text(c.Name), Order: k + 1})
			}
			out.Parts = append(out.Parts, part)
		}
	}
	for _, k := range s.Kinds {
		out.Kinds = append(out.Kinds, mc.StructureKinds{Slug: mc.Slug(k.Slug), Name: mc.Text(k.Name), Description: mc.TextOrEmpty(k.Description)})
	}
	return out
}

func exclusionOf(e model.Exclusion) mc.Exclusion {
	out := mc.Exclusion{
		Overlay:  mc.Slug(e.Overlay),
		Rule:     mc.ID(e.Rule),
		Number:   e.Number,
		Decision: mc.Slug(e.Decision),
		Who:      mc.Text(e.Who),
		When:     mc.Timestamp(e.When),
	}
	if l := e.Lifted; l != nil {
		out.Lifted = &mc.ExclusionLifted{Decision: mc.Slug(l.Decision), Who: mc.Text(l.Who), When: mc.Timestamp(l.When)}
	}
	return out
}

func (w *bundleWriter) decisions() []mc.Decision {
	var out []mc.Decision
	for _, d := range w.b.Book.Decisions {
		out = append(out, w.decision(d))
	}
	return out
}

// decision is d as the contract holds it. A cited binding, which the book
// writes "<rule id> <tool> <key>", is the tool's entry it cites, tool/key, as
// a rule's bindings name it; its rule is among the cited rules where the
// decision names it. A cite of another shape is refused by name.
func (w *bundleWriter) decision(d model.Decision) mc.Decision {
	out := mc.Decision{
		Slug:         mc.Slug(d.Slug),
		Title:        mc.Text(d.Title),
		Text:         mc.Text(d.Text),
		Rejected:     mapped(d.Rejected, func(v string) mc.Text { return mc.Text(v) }),
		Who:          mc.Text(d.Who),
		Date:         mc.Date(d.Date),
		Supersedes:   slugOrNil(d.Supersedes),
		SupersededBy: slugOrNil(d.SupersededBy),
	}
	if c := d.Cites; c != nil {
		out.Cites = &mc.DecisionCites{
			Sources: mapped(c.Sources, func(v string) mc.Slug { return mc.Slug(v) }),
			Rules:   mapped(c.Rules, func(v model.RuleID) mc.ID { return mc.ID(v) }),
		}
		for _, v := range c.Bindings {
			f := strings.Fields(v)
			if len(f) != 3 {
				w.refuse("decision %s: the cited binding %q is not <rule id> <tool> <key>", d.Slug, v)
				continue
			}
			out.Cites.Bindings = append(out.Cites.Bindings, entryText(f[1], f[2]))
		}
	}
	return out
}

func (w *bundleWriter) sources() []mc.Source {
	var out []mc.Source
	for _, s := range w.b.Book.Sources {
		out = append(out, w.source(s))
	}
	return out
}

// sourceKinds are the contract's words for the format's kinds of source: the
// format writes a kind of two words with a hyphen, the contract with a space.
func sourceKinds() map[model.SourceKind]mc.SourceKind {
	return map[model.SourceKind]mc.SourceKind{
		model.SourceStandard:       mc.SourceKindStandard,
		model.SourceGuide:          mc.SourceKindGuide,
		model.SourceStudy:          mc.SourceKindStudy,
		model.SourceIncident:       mc.SourceKindIncident,
		model.SourceDecisionRecord: mc.SourceKindDecisionRecord,
		model.SourceVendorDocument: mc.SourceKindVendorDocument,
		model.SourceOwnDecision:    mc.SourceKindOwnDecision,
	}
}

// source is s as the contract holds it, its kind in the contract's words. A
// kind the contract has no word for is refused by name.
func (w *bundleWriter) source(s model.Source) mc.Source {
	kind, ok := sourceKinds()[s.Kind]
	if !ok {
		w.refuse("source %s: contract %s has no kind %q", s.Slug, w.b.Contract, s.Kind)
	}
	return mc.Source{
		Slug:        mc.Slug(s.Slug),
		Kind:        kind,
		Title:       mc.Text(s.Title),
		Locator:     mc.TextOrEmpty(s.Locator),
		Attribution: mc.TextOrEmpty(s.Attribution),
	}
}

// checkerCodeOf is one artifact of checker code as the contract holds it: a
// parent's or an import's by reference, at the digest its rulebook lists.
func checkerCodeOf(c model.CheckerRecord) mc.CheckerCode {
	return mc.CheckerCode{
		Name:         mc.Slug(c.Name),
		Publisher:    mc.Text(c.Publisher),
		Digest:       mc.Digest(c.Digest),
		Tool:         mc.Text(c.Tool),
		TestsPresent: c.TestsPresent,
		ReviewedBy:   mapped(c.ReviewedBy, func(s string) mc.Text { return mc.Text(s) }),
		Licence:      mc.TextOrEmpty(c.Licence),
		ByReference:  c.From != "",
	}
}

// historyOf is a history step as the contract holds it. Its status is the
// status of after, written from that one value, so the two never differ.
func historyOf(h model.HistoryEntry) mc.HistoryEntry {
	out := mc.HistoryEntry{
		Number:   h.Number,
		Kind:     mc.Slug(h.Kind),
		Entity:   mc.Text(h.Entity),
		After:    lifecycleOf(h.After),
		Who:      mc.Text(h.Who),
		When:     mc.Timestamp(h.When),
		Plan:     mc.Digest(h.Plan),
		Decision: slugOrNil(h.Decision),
	}
	if h.Before != nil {
		out.Before = lifecycleOf(*h.Before)
	}
	if h.Command != "" {
		c := mc.Text(h.Command)
		out.Command = &c
	}
	if h.After.Status != "" {
		s := mc.Status(h.After.Status)
		out.Status = &s
	}
	return out
}

// lifecycleOf is the fields of a lifecycle that are set, by their names in
// the history file.
func lifecycleOf(l model.Lifecycle) canon.Object {
	out := canon.Object{}
	for _, f := range []struct{ name, v string }{
		{"status", string(l.Status)},
		{"owner", l.Owner},
		{"review_by", l.ReviewBy},
		{"zero_by", l.ZeroBy},
		{"replaced_by", string(l.ReplacedBy)},
		{"literal", l.Literal},
	} {
		if f.v != "" {
			out[f.name] = canon.String(f.v)
		}
	}
	return out
}

// coverageOf is both directions as the bundle lists them, each in its order
// as text: each rule a binding explains an entry for, and each entry a rule
// explains, as tool/key, once, as a rule's bindings name it. The coverage's
// unit is a tool's entry at a target, "target: key"; the bundle names an entry
// without its target wherever it names one.
func coverageOf(c model.Coverage, rules []model.Rule) *mc.BundleDocumentCoverage {
	out := &mc.BundleDocumentCoverage{}
	for _, r := range c.BoundRules(rules) {
		out.RulesToBindings = append(out.RulesToBindings, mc.ID(r.ID))
	}
	seen := map[string]bool{}
	for _, e := range c.Entries {
		_, key, _ := strings.Cut(e.Entry, ": ")
		if t := e.Tool + "/" + key; len(e.Rules) > 0 && !seen[t] {
			seen[t] = true
			out.BindingsToRules = append(out.BindingsToRules, entryText(e.Tool, key))
		}
	}
	slices.SortFunc(out.RulesToBindings, func(a, b mc.ID) int { return canon.Compare(string(a), string(b)) })
	slices.SortFunc(out.BindingsToRules, func(a, b mc.Text) int { return canon.Compare(string(a), string(b)) })
	return out
}

// valueOf is a binding's value or options, as the format read them, in
// canon's tree: the plain values ordered.Plain gives and nothing else.
func valueOf(v any) (canon.Value, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case bool:
		return canon.Bool(x), nil
	case int:
		return canon.Int(x), nil
	case int64:
		return canon.Int(x), nil
	case float64:
		return canon.Float(x), nil
	case string:
		return canon.String(x), nil
	case []any:
		out := make(canon.Array, 0, len(x))
		for _, e := range x {
			c, err := valueOf(e)
			if err != nil {
				return nil, err
			}
			if c == nil {
				c = canon.Null{}
			}
			out = append(out, c)
		}
		return out, nil
	case map[string]any:
		return objectOf(x)
	}
	return nil, fmt.Errorf("a %T has no form in the contract", v)
}

// objectOf is m as the contract's object, each value by valueOf and a nil
// one as null.
func objectOf(m map[string]any) (canon.Object, error) {
	out := canon.Object{}
	for k, e := range m {
		c, err := valueOf(e)
		if err != nil {
			return nil, err
		}
		if c == nil {
			c = canon.Null{}
		}
		out[k] = c
	}
	return out, nil
}

// listed is s, or an empty list for none: a list the schema requires is
// written empty, never absent.
func listed[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func slugOrNil(s string) *mc.Slug {
	if s == "" {
		return nil
	}
	v := mc.Slug(s)
	return &v
}

func idOrNil(s model.RuleID) *mc.ID {
	if s == "" {
		return nil
	}
	v := mc.ID(s)
	return &v
}

func dateOrNil(s string) *mc.Date {
	if s == "" {
		return nil
	}
	v := mc.Date(s)
	return &v
}
