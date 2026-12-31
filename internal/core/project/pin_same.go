package project

// The pin's pairs (spec S28): the decisions, own changes and recorded findings
// of an old rule count for a new one.

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// sameMember is the pin's member that holds its pairs.
const sameMember = "same"

// same is the pin's same member: pairs of an old and a new rule id, no old one
// twice and none its own new one. nil when the pin has none.
func (r pinReader) same(top *ordered.Map) ([]model.PinPair, error) {
	raw, ok := top.Get(sameMember)
	if !ok {
		return nil, nil
	}
	at := top.KeyLine(sameMember)
	shape := func() error {
		return r.refuse(at, "same must be a list, at least one object with old, the id the project's lines name, and new, the rule they count for")
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, shape()
	}
	out := make([]model.PinPair, len(list))
	for i, v := range list {
		o, object := v.(*ordered.Map)
		if !object || o.Len() != 2 {
			return nil, shape()
		}
		was, _ := o.Get("old")
		is, _ := o.Get("new")
		from, fromText := was.(string)
		to, toText := is.(string)
		switch {
		case !fromText || !toText || from == "" || to == "":
			return nil, shape()
		case from == to:
			return nil, r.refuse(at, "same pairs %s with itself", memberWord(from))
		case slices.ContainsFunc(out[:i], func(p model.PinPair) bool { return p.Old == from }):
			return nil, r.refuse(at, "same has %s as old twice", memberWord(from))
		}
		out[i] = model.PinPair{Old: from, New: to}
	}
	return out, nil
}

// sameTree is same as the pin holds it.
func sameTree(pairs []model.PinPair) []any {
	out := make([]any, len(pairs))
	for i, p := range pairs {
		m := ordered.NewMap(0)
		m.Set("old", p.Old, 0)
		m.Set("new", p.New, 0)
		out[i] = m
	}
	return out
}

// PairedWhere is book with each pair it bears out, the others left: a release
// from before a move need not have what the pin pairs.
func PairedWhere(book model.Book, pairs []model.PinPair) model.Book {
	for _, pair := range pairs {
		if got, err := Paired("", book, []model.PinPair{pair}); err == nil {
			book = got
		}
	}
	return book
}

// Paired is book with the old id of each of pairs among the earlier ids of its
// new rule, so whatever names the old one counts for the new one. file is the
// pin's path. It refuses a new one the book lacks, and an old one that is a
// rule of the book or an earlier id of another.
func Paired(file string, book model.Book, pairs []model.PinPair) (model.Book, error) {
	if len(pairs) == 0 {
		return book, nil
	}
	book.Rules = slices.Clone(book.Rules)
	for _, p := range pairs {
		refuse := func(format string, args ...any) (model.Book, error) {
			return model.Book{}, &PinError{finding(file, 0, format, args...)}
		}
		to, ok := ruleNamed(book.Rules, p.New)
		if !ok {
			return refuse("same names %s as new, and no rulebook the pin follows has that rule", model.Shown(p.New))
		}
		if had, ok := ruleNamed(book.Rules, p.Old); ok {
			if had.ID != to.ID {
				return refuse("same names %s as old, and the rule %s still goes by it", model.Shown(p.Old), model.Shown(string(had.ID)))
			}
			if string(had.ID) == p.Old {
				return refuse("same pairs %s with itself", model.Shown(p.Old))
			}
			continue
		}
		at := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return r.ID == to.ID })
		book.Rules[at].Aliases = append(slices.Clone(to.Aliases), model.RuleID(p.Old))
	}
	return book, nil
}
