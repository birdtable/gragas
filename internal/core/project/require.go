package project

// The fields a line of the project must hold: the pin's require, and each
// rulebook's. A line is a skip, a change or a level of the pin or of a
// package's; a take is free.

import (
	"cmp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// requireMember is the member of a pin, and of rulebook.json, that names them.
const requireMember = "require"

// The fields require can name, in the order they are asked and shown.
const (
	FieldReason     = "reason"
	FieldOwner      = "owner"
	FieldApprovedBy = "approved_by"
	FieldReviewBy   = "review_by"
)

// RequireFields are the fields require can name.
func RequireFields() []string {
	return []string{FieldReason, FieldOwner, FieldApprovedBy, FieldReviewBy}
}

// require is the pin's require member, nil when the pin has none: a list of at
// least one of the fields, none twice.
func (r pinReader) require(top *ordered.Map) ([]string, error) {
	raw, ok := top.Get(requireMember)
	if !ok {
		return nil, nil
	}
	at := top.KeyLine(requireMember)
	const whole = "require must be a list of fields, at least one of reason, owner, approved_by and review_by: take it out to ask for none"
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(at, whole)
	}
	var out []string
	for _, v := range list {
		field, ok := v.(string)
		switch {
		case !ok:
			return nil, r.refuse(at, whole)
		case !slices.Contains(RequireFields(), field):
			return nil, r.refuse(at, "require names %s, which no line holds: it takes reason, owner, approved_by and review_by", asJSON(field))
		case slices.Contains(out, field):
			return nil, r.refuse(at, "require names %s twice", ownWord(field))
		}
		out = append(out, field)
	}
	return out, nil
}

// Asking is who asks which fields of the lines of one project.
type Asking struct {
	pin   model.Pin
	books []model.BookAsks
	rules []model.Rule
	take  []model.Take
	// implied are the tags each tag implies, which a line of a tag takes out
	// with it.
	implied Implications
	// unwritten says that the project has no pin file yet.
	unwritten bool
}

// Unwritten is a for a project with no pin file yet, whose refusal says to
// write the file and not only a line into it.
func (a Asking) Unwritten() Asking {
	a.unwritten = true
	return a
}

// AskingOf is what pin and the rulebooks of book ask. book is the release, or
// the releases joined, that the project takes.
func AskingOf(pin model.Pin, book model.Book) Asking {
	books := book.Asks
	if len(books) == 0 {
		books = book.Identity.AskedBy(pin.Rulebook)
	}
	return Asking{pin: pin, books: books, rules: book.Rules, take: TakeOf(pin, book.Rules), implied: ImplicationsOf(book.Vocabulary)}
}

// Asked is one field a line must hold and who asks for it.
type Asked struct {
	Field string
	// Project says the project asks, and Rulebooks are the rulebooks that do.
	Project   bool
	Rulebooks []string
}

// By says who asks, with the verb: "the project asks", "the project and the
// rulebook base ask".
func (a Asked) By() string {
	var who []string
	if a.Project {
		who = append(who, "the project")
	}
	names := make([]string, len(a.Rulebooks))
	for i, n := range a.Rulebooks {
		names[i] = model.Shown(n)
	}
	switch len(names) {
	case 0:
	case 1:
		who = append(who, "the rulebook "+names[0])
	default:
		who = append(who, "the rulebooks "+listOf(names))
	}
	verb := " ask"
	if len(who) == 1 && len(a.Rulebooks) < 2 {
		verb += "s"
	}
	return strings.Join(who, " and ") + verb
}

// Skip is what is asked of the line s.
func (a Asking) Skip(s model.Skip) []Asked {
	switch {
	case s.Rule != "":
		return a.asked(true, func(r model.Rule) bool { return LineNames(r, s.Rule, "") })
	case s.Subject != "":
		return a.asked(false, func(r model.Rule) bool { return LineNames(r, "", s.Subject) })
	}
	tags := append([]string{s.Tag}, a.implied[s.Tag]...)
	return a.asked(false, func(r model.Rule) bool {
		return slices.ContainsFunc(tags, func(tag string) bool { return hasTag(r, tag) })
	})
}

// Change is what is asked of the line c.
func (a Asking) Change(c model.PinChange) []Asked {
	return a.asked(true, func(r model.Rule) bool { return LineNames(r, c.Rule, "") })
}

// Level is what is asked of the line k.
func (a Asking) Level(k model.PinLevel) []Asked {
	// the rules that wait can be any of them
	if k.For == model.LevelForNew {
		k.For = model.LevelForAll
	}
	return a.asked(strings.HasPrefix(k.For, model.LevelForRule), func(r model.Rule) bool {
		_, ok := levelNames(k, r)
		return ok
	})
}

// asked is what is asked of a line that covers the rules covers says. A line
// that names its rule by number is of that rule whether take takes it or not;
// any other is of the rules it covers that the project takes.
func (a Asking) asked(byNumber bool, covers func(model.Rule) bool) []Asked {
	of := func(b model.BookAsks) bool {
		return slices.ContainsFunc(a.rules, func(r model.Rule) bool {
			return !r.Own && ofRulebook(a.pin, r, cmp.Or(b.Of, b.Rulebook)) && (b.Rules == nil || slices.Contains(b.Rules, string(r.ID))) &&
				covers(r) && (byNumber || a.taken(r))
		})
	}
	var touched []model.BookAsks
	for _, b := range a.books {
		if of(b) {
			touched = append(touched, b)
		}
	}
	var out []Asked
	for _, field := range RequireFields() {
		one := Asked{Field: field, Project: slices.Contains(a.pin.Require, field)}
		for _, b := range touched {
			if slices.Contains(b.Require, field) && !slices.Contains(one.Rulebooks, b.Rulebook) {
				one.Rulebooks = append(one.Rulebooks, b.Rulebook)
			}
		}
		if one.Project || len(one.Rulebooks) > 0 {
			out = append(out, one)
		}
	}
	return out
}

// taken says whether the project takes r: with no take, every rule.
func (a Asking) taken(r model.Rule) bool {
	return len(a.take) == 0 || slices.ContainsFunc(a.take, func(k model.Take) bool { return LineNames(r, k.Rule, k.Subject) })
}

// hasTag says whether the tag, dimension:name, puts r in: a part by the first
// word of the rule's id, as Applies does, and any tag its scope names.
func hasTag(r model.Rule, tag string) bool {
	dimension, name, _ := strings.Cut(tag, ":")
	if dimension == model.PartDimension && r.ID.Part() == name {
		return true
	}
	sc := r.Scope
	switch {
	case sc == nil:
		return false
	case dimension == model.PartDimension:
		return slices.Contains(sc.Parts, name)
	case dimension == model.KindDimension:
		return slices.Contains(sc.Kinds, name)
	}
	return slices.Contains(sc.Tags, tag)
}

// LineFields are the fields of one line that require can name, "" where the
// line holds none.
type LineFields struct{ Reason, Owner, ApprovedBy, ReviewBy string }

// Of is the field named.
func (f LineFields) Of(field string) string {
	switch field {
	case FieldReason:
		return f.Reason
	case FieldOwner:
		return f.Owner
	case FieldApprovedBy:
		return f.ApprovedBy
	case FieldReviewBy:
		return f.ReviewBy
	}
	return ""
}
