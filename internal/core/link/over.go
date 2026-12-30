package link

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// Effective is the rulebook an overlay and its parent make together (S3, S54):
// the parent's rules that no standing exclusion of the overlay removes, then
// the overlay's own, each whole, under the overlay's identity, decisions and
// history. A parent's binding that one of the overlay's tightens is in it, as an
// import's is in the overlay's own book: ChainOf reads which of the two holds.
func Effective(book, parent model.Book) model.Book {
	out := book
	out.Rules = slices.Concat(remaining(book, parent), book.Rules)
	return out
}

// remaining is the parent's rules without those the overlay excludes.
func remaining(book, parent model.Book) []model.Rule {
	return slices.DeleteFunc(slices.Clone(parent.Rules), func(r model.Rule) bool {
		return slices.ContainsFunc(book.Exclusions, func(x model.Exclusion) bool {
			return x.Lifted == nil && x.Overlay == book.Identity.Name && x.Rule == r.ID
		})
	})
}

// ChainOver is ChainOf over an overlay and its parent. A conflict one of the
// overlay's own bindings is a side of is read as the overlay's own are, by its
// identity and its decisions. One between bindings of the parent alone is read
// by the parent's: which tools' settings its owners write themselves, and which
// of its rules a decision names, is the parent's to say. The parent's bindings
// that a tighter one replaces are no side of either.
func ChainOver(book, parent model.Book, rank func(tool string) Rank) model.Chain {
	out := ChainOf(Effective(book, parent), rank)
	own := map[model.RuleID]bool{}
	for _, r := range book.Rules {
		own[r.ID] = true
	}
	out.Conflicts = slices.DeleteFunc(out.Conflicts, func(c model.Conflict) bool {
		return !slices.ContainsFunc(c.Sides, func(s model.ConflictSide) bool { return own[s.Rule] })
	})
	alone := parent
	alone.Rules = remaining(book, parent)
	for i, r := range alone.Rules {
		alone.Rules[i].Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), func(b model.Binding) bool {
			return slices.Contains(out.Tightened, b.Ref(r.ID))
		})
	}
	out.Conflicts = append(out.Conflicts, Conflicts(alone, rank)...)
	return out
}
