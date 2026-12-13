package audit

import (
	"slices"

	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/sharedrow"
)

// SharedOwner is a row of the shared registry (gate/shared.yaml) whose ban
// the lint config renders with an exclusion for the row's owner: the row's
// name and its owner package. Only a row that is banned and bans a call has
// one.
type SharedOwner struct {
	Row     string
	Package string
}

// ownerRepr is the text the count gives the exclusion that lets o's package,
// and no folder below it, make the calls o's row bans elsewhere: the row's
// own path, the one linter forbidigo, and the row's own "belongs to" message,
// all three spelled by sharedrow, the one place the generator spells them too,
// written as the count writes any exclusion (ordered.Repr). It is the form the
// layers generator renders, so a different path, linter, message or key order
// is another text.
func ownerRepr(o SharedOwner) string {
	m := ordered.NewMap(0)
	m.Set("path", sharedrow.PackageFiles(o.Package), 0)
	m.Set("linters", []any{sharedrow.Linter}, 0)
	m.Set("text", sharedrow.OwnerPattern(o.Row), 0)
	return ordered.Repr(m)
}

// WithoutOwners is rows less the linter exclusions that are a row's owner
// exclusion: each of owners takes out the rows of its exact form, and no other
// exclusion, so one for a package that is not the row's owner, one for a row
// the registry does not hold, and one in any other form are all still counted.
// The owner's own calls are what the registry grants, not debt. What is left
// keeps its order.
func WithoutOwners(rows []Counted, owners []SharedOwner) []Counted {
	if len(owners) == 0 {
		return rows
	}
	own := map[string]bool{}
	for _, o := range owners {
		own[ownerRepr(o)] = true
	}
	return slices.DeleteFunc(slices.Clone(rows), func(c Counted) bool { return c.Kind == KindExclusion && own[c.Text] })
}
