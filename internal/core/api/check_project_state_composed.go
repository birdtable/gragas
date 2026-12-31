package coreapi

import (
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// composedOver is whether the layers id names hold its base as it names it, as
// a release over a base writes them: a row of bases written by hand beside a
// base doesn't say the base's rules are in.
func composedOver(id model.RulebookIdentity) bool {
	return slices.ContainsFunc(id.Bases, func(b model.Base) bool {
		return b.Name == id.Base.Name && b.Version == id.Base.Version && b.Fingerprint == id.Base.Fingerprint
	})
}

// identitiesOf are the identity of each rulebook of b: the first's, and each
// later one's of a join, in name order.
func identitiesOf(b model.Book) []model.RulebookIdentity {
	out := []model.RulebookIdentity{b.Identity}
	for _, name := range slices.Sorted(maps.Keys(b.Others)) {
		out = append(out, b.Others[name])
	}
	return out
}

// uncomposedBases is uncomposedBase's row for each rulebook of b.
func uncomposedBases(b model.Book, show func(string) string) []model.NotChecked {
	var out []model.NotChecked
	for _, id := range identitiesOf(b) {
		out = append(out, uncomposedBase(id, show)...)
	}
	return out
}

// heldToBase refuses a book that names a base its layers do not hold, so that
// nothing is released, proven or passed without the base's rules.
func heldToBase(id model.RulebookIdentity) error {
	if id.Base == nil || composedOver(id) {
		return nil
	}
	return &ParentError{Msg: format.RulebookFile + ": base is named, and the base's rules are not in what was read: write rulebook.json as plain JSON with base under its own key"}
}

// uncomposedBase is the row for a book on a base that is not composed into it,
// as a folder's is: a run judges the book's own rules and none of the base's.
// show masks the base's name.
func uncomposedBase(id model.RulebookIdentity, show func(string) string) []model.NotChecked {
	if id.Base == nil || composedOver(id) {
		return nil
	}
	name := "another one (its name is not shown)"
	if model.SecretFault(id.Base.Name) == "" {
		name = show(id.Base.Name)
	}
	return []model.NotChecked{{Msg: "the rules of the base " + name + " were not judged: this run reads the rulebook's own lines only"}}
}
