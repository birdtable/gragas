package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
)

// unknownNames is the usage error of a form that gives a part or a kind the
// release's book does not have, all of them in one, and nil for none: a pin with
// such a name is one check is not ready on. A name the pin it replaces holds
// was given by nobody now, and check says what is wrong with it.
func (f ProjectInit) unknownNames(book model.Book) error {
	parts, kinds := partsLacking(book, f.Parts), f.kindsUnknown(book)
	old := f.replaced
	if f.moved != nil {
		old = f.moved
	}
	if old != nil {
		parts, kinds = without(parts, old.Parts()), without(kinds, old.Kinds())
	}
	var why []string
	if len(parts) > 0 {
		why = append(why, f.unknownWords("--parts", "part", ShownPieces(parts, f.Parts), partsOf(book)))
	}
	if len(kinds) > 0 {
		why = append(why, f.unknownWords("--kinds", "kind", ShownPieces(kinds, f.Kinds), kindsOf(book)))
	}
	if len(why) == 0 {
		return nil
	}
	return &apply.UsageError{Reason: strings.Join(why, "; "), Hint: "gragas help init"}
}

// kindsUnknown is the kinds of the form that the book does not have, none where
// the book states no kind.
func (f ProjectInit) kindsUnknown(book model.Book) []string {
	if len(book.Structure.Kinds) == 0 {
		return nil
	}
	return kindsLacking(book, f.Kinds)
}

// UnknownKinds is what the plan of f would say of the kinds f gives that the
// release does not have, "" for none: a question says it and asks again.
func (c ProjectChoices) UnknownKinds(f ProjectInit) string {
	unknown := f.kindsUnknown(c.Book)
	if len(unknown) == 0 {
		return ""
	}
	return f.unknownWords("--kinds", "kind", ShownPieces(unknown, f.Kinds), kindsOf(c.Book))
}

// Kinds are the kinds the release has, in its order.
func (c ProjectChoices) Kinds() []string { return kindsOf(c.Book) }

// unknownWords says that flag gives names that are no word (a part, a kind) of
// the release, and which ones it has.
func (f ProjectInit) unknownWords(flag, word string, names, has []string) string {
	said := flag + " gives " + strings.Join(names, ", ") + ", which release " + f.Version + " of " + f.Rulebook + " does not have; "
	if len(has) == 0 {
		return said + "it has no " + word
	}
	return said + "its " + word + "s are " + strings.Join(has, ", ")
}

// partsOf is the parts of the book, in the order its layers list them.
func partsOf(book model.Book) []string {
	var out []string
	for _, layer := range book.Structure.Layers {
		for _, part := range layer.Parts {
			out = append(out, part.Slug)
		}
	}
	return out
}

// kindsOf is the kinds the book states, in its order.
func kindsOf(book model.Book) []string {
	var out []string
	for _, k := range book.Structure.Kinds {
		out = append(out, k.Slug)
	}
	return out
}

// without is names less those in drop.
func without(names, drop []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return slices.Contains(drop, n) })
}
