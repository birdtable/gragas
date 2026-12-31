package link

// Several rulebooks as one. A project whose pin names more than one reads them
// as one book, so that everything after the join asks one book as it did.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// NamedBook is one rulebook of a pin: the name the pin gives it and its book.
type NamedBook struct {
	Name string
	Book model.Book
}

// Join is the books of a pin, in the pin's order, as one. The first book's rules,
// sources and decisions keep their ids. Every one of a later book is written
// <name>:<id>, whether an earlier book has the id or not, so that an id never
// changes its meaning because another book moved. A rule an earlier book has
// under the same id with the same content, wherever each says it was born,
// stands once, under that book's written id. Each rule of a join of two or more names the books it came from.
// One book is answered as it is.
func Join(books []NamedBook) (model.Book, error) {
	out, _, err := JoinNamed(books)
	return out, err
}

// JoinNamed is Join with, for each book, what the join writes each of its rule
// ids and aliases as; none for one book, which keeps its own.
func JoinNamed(books []NamedBook) (model.Book, []map[model.RuleID]model.RuleID, error) {
	if len(books) == 1 {
		return books[0].Book, nil, nil
	}
	if len(books) == 0 {
		return model.Book{}, nil, nil
	}
	j := joined{
		out: model.Book{Identity: books[0].Book.Identity, Anchors: map[model.RuleID]string{}, ToolParts: map[string][]string{},
			Others: map[string]model.RulebookIdentity{}},
		stands:    map[model.RuleID][]joinedRule{},
		sources:   map[string]model.Source{},
		decisions: map[string]model.Decision{},
	}
	for i, b := range books {
		prefix := ""
		if i > 0 {
			prefix = b.Name + ":"
			j.out.Others[b.Name] = b.Book.Identity
		}
		written := j.rules(b, prefix)
		j.asks(b, written)
		j.locks(b, written)
		if err := j.words(b, i == 0); err != nil {
			return model.Book{}, nil, err
		}
	}
	j.toolParts(books)
	slices.SortStableFunc(j.out.Signs, func(a, b model.Sign) int {
		return cmp.Or(strings.Compare(a.Dimension, b.Dimension), strings.Compare(a.Tag, b.Tag))
	})
	return j.out, j.written, nil
}

// asks keeps b's require, and that of each layer below it, under the name the
// pin gives b, a layer's rules by what the join calls them.
func (j *joined) asks(b NamedBook, written map[model.RuleID]model.RuleID) {
	for _, one := range b.Book.Identity.AskedBy(b.Name) {
		one.Rules = writtenAs(written, one.Rules)
		j.out.Asks = append(j.out.Asks, one)
	}
}

// locks keeps b's locked rules, and those of each layer below it, under the name
// the pin gives b, each rule by what the join calls it.
func (j *joined) locks(b NamedBook, written map[model.RuleID]model.RuleID) {
	for _, one := range b.Book.Identity.LockedBy(b.Name) {
		one.Lock = writtenAs(written, one.Lock)
		one.Allow = slices.Clone(one.Allow)
		for i, a := range one.Allow {
			one.Allow[i].Rule = writtenAs(written, []string{a.Rule})[0]
		}
		j.out.Locks = append(j.out.Locks, one)
	}
}

// writtenAs is names, each a rule's id by what written says the join calls it,
// and as it is where it says nothing. nil stays nil.
func writtenAs(written map[model.RuleID]model.RuleID, names []string) []string {
	if names == nil {
		return nil
	}
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = name
		if w, ok := written[model.RuleID(name)]; ok {
			out[i] = string(w)
		}
	}
	return out
}

// joined is a join being made.
type joined struct {
	out model.Book
	// stands are, by the id a book writes, the rules of the join that had it.
	stands    map[model.RuleID][]joinedRule
	sources   map[string]model.Source
	decisions map[string]model.Decision
	// written is JoinNamed's, one for each book joined so far.
	written []map[model.RuleID]model.RuleID
}

// joinedRule is a rule of the join: it as its own book writes it, and where it
// stands in the join.
type joinedRule struct {
	rule model.Rule
	at   int
}

// rules adds the rules of b, each that no earlier book has under prefix, and
// answers what the join calls each id b writes.
func (j *joined) rules(b NamedBook, prefix string) map[model.RuleID]model.RuleID {
	// what b calls a rule, and what the join does
	written := map[model.RuleID]model.RuleID{}
	j.written = append(j.written, written)
	var added []model.Rule
	for _, r := range b.Book.Rules {
		same := slices.IndexFunc(j.stands[r.ID], func(s joinedRule) bool { return model.SameRule(s.rule, r) })
		if same >= 0 {
			held := &j.out.Rules[j.stands[r.ID][same].at]
			held.Books = append(slices.Clone(held.Books), b.Name)
			written[r.ID] = held.ID
			for _, a := range r.Aliases {
				written[a] = model.RuleID(aliasIn(held.ID, a))
			}
			continue
		}
		added = append(added, r)
		written[r.ID] = model.RuleID(prefix) + r.ID
		for _, a := range r.Aliases {
			written[a] = model.RuleID(prefix) + a
		}
	}
	name := func(id model.RuleID) model.RuleID {
		if w, ok := written[id]; ok {
			return w
		}
		if id == "" {
			return ""
		}
		return model.RuleID(prefix) + id
	}
	for _, r := range added {
		j.stands[r.ID] = append(j.stands[r.ID], joinedRule{rule: r, at: len(j.out.Rules)})
		out := renamed(r, prefix, name)
		out.Books = []string{b.Name}
		j.out.Rules = append(j.out.Rules, out)
	}
	for _, r := range b.Book.Clashed {
		j.out.Clashed = append(j.out.Clashed, renamed(r, prefix, name))
	}
	for id, at := range b.Book.Anchors {
		if _, held := j.out.Anchors[name(id)]; !held {
			j.out.Anchors[name(id)] = at
		}
	}
	return written
}

// aliasIn is the alias a of a later book's rule as it is written on the rule
// held, which stands for it: under held's book.
func aliasIn(held, a model.RuleID) string {
	if book, _, ok := held.Booked(); ok {
		return book + ":" + string(a)
	}
	return string(a)
}

// renamed is r with every rule id it writes as name has it, and every source and
// decision it cites under prefix.
func renamed(r model.Rule, prefix string, name func(model.RuleID) model.RuleID) model.Rule {
	all := func(ids []model.RuleID) []model.RuleID {
		out := slices.Clone(ids)
		for i := range out {
			out[i] = name(out[i])
		}
		return out
	}
	r.ID, r.ReplacedBy, r.Aliases = name(r.ID), name(r.ReplacedBy), all(r.Aliases)
	if r.Relations != nil {
		x := *r.Relations
		x.Relates, x.Conflicts, x.Depends, x.Covers = all(x.Relates), all(x.Conflicts), all(x.Depends), all(x.Covers)
		r.Relations = &x
	}
	if r.Replaces != nil {
		x := *r.Replaces
		x.Rule = name(x.Rule)
		r.Replaces = &x
	}
	r.Bindings = slices.Clone(r.Bindings)
	for i := range r.Bindings {
		r.Bindings[i].Tightens = name(r.Bindings[i].Tightens)
	}
	r.Sources = slices.Clone(r.Sources)
	for i := range r.Sources {
		r.Sources[i].Ref = prefix + r.Sources[i].Ref
	}
	return r
}

// words adds to the join what b says beside its rules: its structure, its terms,
// sources and decisions, its signs and its vocabulary.
func (j *joined) words(b NamedBook, first bool) error {
	out, in := &j.out, b.Book
	out.Structure.Format = cmp.Or(out.Structure.Format, in.Structure.Format)
	out.Structure.Layers = addMissing(out.Structure.Layers, in.Structure.Layers, func(l model.Layer) string { return l.Slug }, func(a, b model.Layer) model.Layer {
		a.Parts = addMissing(a.Parts, b.Parts, func(p model.Part) string { return p.Slug }, func(a, b model.Part) model.Part {
			a.Concerns = addMissing(a.Concerns, b.Concerns, func(c model.Concern) string { return c.Slug }, nil)
			return a
		})
		return a
	})
	out.Structure.Kinds = addMissing(out.Structure.Kinds, in.Structure.Kinds, func(k model.ProgramKind) string { return k.Slug }, nil)
	prefix := ""
	if !first {
		prefix = b.Name + ":"
	}
	for _, s := range in.Sources {
		s.Slug = prefix + s.Slug
		out.Sources = append(out.Sources, s)
	}
	for _, d := range in.Decisions {
		d.Slug = prefix + d.Slug
		out.Decisions = append(out.Decisions, d)
	}
	for _, t := range in.Terms {
		if i := slices.IndexFunc(out.Terms, func(x model.Term) bool { return x.Slug == t.Slug }); i >= 0 {
			if out.Terms[i] == t {
				continue
			}
			t.Slug = prefix + t.Slug
		}
		out.Terms = append(out.Terms, t)
	}
	for _, s := range in.Signs {
		if !slices.Contains(out.Signs, s) {
			out.Signs = append(out.Signs, s)
		}
	}
	if s := in.Identity.Settings; s != nil && s.AgentsMaxFileBytes > 0 {
		// the smaller limit holds
		if had := out.Identity.Settings; had == nil || had.AgentsMaxFileBytes == 0 || s.AgentsMaxFileBytes < had.AgentsMaxFileBytes {
			out.Identity.Settings = s
		}
	}
	for _, tool := range in.Identity.HandWrittenPresets {
		if !slices.Contains(out.Identity.HandWrittenPresets, tool) {
			out.Identity.HandWrittenPresets = append(slices.Clone(out.Identity.HandWrittenPresets), tool)
		}
	}
	return j.vocabulary(b)
}

// vocabulary adds b's. A place two books ask for in two shapes is refused, for a
// project fills it in once.
func (j *joined) vocabulary(b NamedBook) error {
	v, in := &j.out.Vocabulary, b.Book.Vocabulary
	v.Dimensions = addMissing(v.Dimensions, in.Dimensions, func(d model.Dimension) string { return d.ID }, nil)
	v.Tags = addMissing(v.Tags, in.Tags, func(t model.VocabularyTag) string { return t.Dimension + ":" + t.ID }, func(a, b model.VocabularyTag) model.VocabularyTag {
		a.Implies = append(slices.Clone(a.Implies), b.Implies...)
		slices.Sort(a.Implies)
		a.Implies = slices.Compact(a.Implies)
		return a
	})
	if len(v.RuleFileDimensions) == 0 {
		v.RuleFileDimensions = in.RuleFileDimensions
	}
	for _, p := range in.Places {
		i := slices.IndexFunc(v.Places, func(x model.Place) bool { return x.ID == p.ID })
		switch {
		case i < 0:
			v.Places = append(v.Places, p)
		case v.Places[i].Shape != p.Shape:
			return fmt.Errorf("the rulebook %s asks for the place %s as %s, and an earlier one of the pin as %s: a project fills it in once", b.Name, p.ID, p.Shape, v.Places[i].Shape)
		}
	}
	return nil
}

// toolParts joins the parts each tool is for. A book that binds a tool and names
// no part for it has it for every project, so the join does too.
func (j *joined) toolParts(books []NamedBook) {
	every := map[string]bool{}
	for _, b := range books {
		for _, r := range b.Book.Rules {
			for _, bd := range r.Bindings {
				if len(b.Book.ToolParts[bd.Tool]) == 0 {
					every[bd.Tool] = true
				}
			}
		}
	}
	for _, b := range books {
		for tool, parts := range b.Book.ToolParts {
			if every[tool] {
				continue
			}
			all := append(slices.Clone(j.out.ToolParts[tool]), parts...)
			slices.Sort(all)
			j.out.ToolParts[tool] = slices.Compact(all)
		}
	}
}

// addMissing is had with each of more whose key it lacks, and with join, where given,
// of the two where it holds one.
func addMissing[T any](had, more []T, key func(T) string, join func(a, b T) T) []T {
	out := slices.Clone(had)
	for _, m := range more {
		i := slices.IndexFunc(out, func(h T) bool { return key(h) == key(m) })
		switch {
		case i < 0:
			out = append(out, m)
		case join != nil:
			out[i] = join(out[i], m)
		}
	}
	return out
}
