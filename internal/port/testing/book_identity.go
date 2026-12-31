package porttest

import (
	"cmp"
	"maps"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
)

// identity is the rows of who the rulebook is. A book that says no kind or
// language is a base rulebook in en.
func (t bookTables) identity(book model.Book) {
	id := book.Identity
	tested := model.Tested{}
	if id.Tested != nil {
		tested = *id.Tested
	}
	var words, reasoning, agents int64
	if b := id.Budgets; b != nil {
		words, reasoning = int64(b.StatementWords), int64(b.ReasoningWords)
	}
	var file any
	if s := id.Settings; s != nil && s.AgentsMaxFileBytes != 0 {
		agents = int64(s.AgentsMaxFileBytes)
		file = agents
	}
	g := id.Governance
	var presetsInTree any
	if id.PresetsInTree != nil {
		presetsInTree = *id.PresetsInTree
	}
	t.add("rulebook", cmp.Or(string(id.Kind), "base"), id.Name, id.Version, cmp.Or(id.Language, "en"), nullable(tested.MinEngine),
		nullable(id.DocsURL), nullable(id.ExplorerURL), nullable(id.DocsProfile), string(g.Contribution), nullable(string(g.CheckerProof)),
		id.Licences.Rules, nullable(id.Licences.CheckerCode), nullable(id.Licences.Presets),
		words, reasoning, int64(g.TrialReleases), int64(g.ReviewDays), file, g.CheckerSecondReviewer, g.DecisionRequired, presetsInTree, id.Private)
	t.asks(id.Require)
	t.locks(id.Lock, id.Allow)
	for _, o := range id.Owners {
		t.add("owners", o, slices.Contains(g.CheckerPublishers, o))
	}
	t.base(id.Base, id.Bases)
	for _, v := range tested.Tools {
		t.add("testedTools", v.Name, v.Version)
	}
	for _, v := range tested.Plugins {
		t.add("testedPlugins", v.Name, v.Version)
	}
	for _, v := range tested.Adapters {
		t.add("testedAdapters", v.Name, v.Version)
	}
	for _, tool := range id.HandWrittenPresets {
		t.add("handPresetTool", tool)
	}
	for _, tool := range slices.Sorted(maps.Keys(book.ToolParts)) {
		for _, part := range book.ToolParts[tool] {
			t.add("toolParts", tool, part)
		}
	}
	for _, sign := range book.Signs {
		id := sign.Tag
		if sign.Dimension == model.KindDimension {
			id = model.KindDimension + "." + id
		}
		t.add("signs", sign.Dimension, id, sign.Pattern, sign.Dependency)
	}
}

// entities is the rows of the terms, the sources and the decisions.
func (t bookTables) entities(book model.Book) {
	for _, x := range book.Terms {
		t.add("terms", x.Slug, x.Definition, nullable(x.Literal), nullable(string(x.Status)))
	}
	for _, s := range book.Sources {
		t.add("cited", s.Slug, string(s.Kind), s.Title, s.Locator, nullable(s.Attribution), nullable(s.Verified))
	}
	for _, d := range book.Decisions {
		t.add("decisions", d.Slug, d.Title, d.Text, d.Who, d.Date, nullable(d.Supersedes), nullable(d.SupersededBy))
		list := func(name string, items []string) {
			for i, item := range items {
				t.add("decisionLists", d.Slug, name, int64(i+1), item)
			}
		}
		list("rejected", d.Rejected)
		if c := d.Cites; c != nil {
			list("sources", c.Sources)
			rules := make([]string, len(c.Rules))
			for i, r := range c.Rules {
				rules[i] = string(r)
			}
			list("rules", rules)
			list("bindings", c.Bindings)
		}
	}
}

// vocabulary is the rows of the dimensions and tags.
func (t bookTables) vocabulary(book model.Book) {
	v := book.Vocabulary
	if len(v.Tags) == 0 {
		v = vocabularyOf(book.Structure, v)
	}
	for _, d := range v.Dimensions {
		t.add("dimensions", d.ID, d.Description, d.WhenMissing)
	}
	for _, tag := range v.Tags {
		t.add("values", tag.ID, tag.Dimension, tag.Description, nullable(tag.Name))
		for _, to := range tag.Implies {
			t.add("implies", tag.ID, to)
		}
	}
	for i, d := range v.RuleFileDimensions {
		t.add("ruleFile", int64(i+1), d)
	}
	for _, p := range v.Places {
		t.add("places", p.ID, p.Shape, p.Line, p.Example, strconv.FormatBool(p.Exempts), strconv.FormatBool(p.One), strconv.FormatBool(p.OwnGroups))
	}
}

// vocabularyOf is v with the tags and dimensions that give structure s: a tag
// a layer, a part, a concern and a kind, in their order.
func vocabularyOf(s model.Structure, v model.Vocabulary) model.Vocabulary {
	tag := func(id, dimension, name string, implies ...string) {
		v.Tags = append(v.Tags, model.VocabularyTag{ID: id, Dimension: dimension, Description: cmp.Or(name, id), Name: name, Implies: implies})
	}
	for _, l := range s.Layers {
		tag(l.Slug, "layer", l.Name)
		for _, p := range l.Parts {
			tag(p.Slug, "part", p.Name, l.Slug)
			for _, c := range p.Concerns {
				tag(p.Slug+"."+c.Slug, "concern", c.Name, p.Slug)
			}
		}
	}
	for _, k := range s.Kinds {
		tag("kind."+k.Slug, "kind", k.Name)
	}
	if len(v.Dimensions) == 0 {
		for _, d := range []string{"layer", "part", "concern", "kind"} {
			v.Dimensions = append(v.Dimensions, model.Dimension{ID: d, Description: d, WhenMissing: "nothing"})
		}
	}
	return v
}

// locks are the rulebook's locked rules and the lines that open one.
func (t bookTables) locks(entries []string, allow []model.Allow) {
	for i, entry := range entries {
		t.add("lock", int64(i+1), entry)
	}
	for _, a := range allow {
		t.add("allow", a.Rule, a.Project, a.Reason, a.Until, nullable(a.Owner), nullable(a.ApprovedBy), nullable(a.ReviewBy))
	}
}

// base adds the rows of a rulebook's base, none for a rulebook with none, and
// of the layers below it.
func (t bookTables) base(b *model.Base, below []model.Base) {
	for _, l := range below {
		t.add("bases", l.Name, l.Version, string(l.Fingerprint))
		for _, entry := range l.Lock {
			t.add("base locks", l.Name, entry)
		}
		for _, field := range l.Require {
			t.add("base require", l.Name, field)
		}
		for _, id := range l.RequireRules {
			t.add("base rules", l.Name, id)
		}
		for _, a := range l.Allow {
			t.add("base allows", l.Name, a.Rule, a.Project, a.Reason, a.Until, nullable(a.Owner), nullable(a.ApprovedBy), nullable(a.ReviewBy))
		}
	}
	if b == nil {
		return
	}
	t.add("base", b.Name, b.Version, nullable(b.Source), nullable(string(b.Fingerprint)))
	for _, p := range b.Publishers {
		t.add("publishers", p)
	}
}

// asks is the rows of the fields the rulebook asks of a project's lines.
func (t bookTables) asks(fields []string) {
	for i, field := range fields {
		t.add("require", int64(i+1), field)
	}
}
