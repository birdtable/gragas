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
// that a tighter one replaces are no side of either. Whether two rules of the
// two layers apply apart is read from the tags of both.
func ChainOver(book, parent model.Book, rank func(tool string) Rank) model.Chain {
	whole := Effective(book, parent)
	whole.Vocabulary = taggedAs(book.Vocabulary, parent.Vocabulary)
	out := ChainOf(whole, rank)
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

// taggedAs is v with w's tags beside its own: which folders a rule applies in
// is read from what both layers say, so the tags of one id are one, which
// implies what either says.
func taggedAs(v, w model.Vocabulary) model.Vocabulary {
	v.Tags = slices.Clone(v.Tags)
	for _, t := range w.Tags {
		i := slices.IndexFunc(v.Tags, func(x model.VocabularyTag) bool { return x.ID == t.ID })
		if i < 0 {
			v.Tags = append(v.Tags, t)
			continue
		}
		implies := slices.Concat(v.Tags[i].Implies, t.Implies)
		slices.Sort(implies)
		v.Tags[i].Implies = slices.Compact(implies)
	}
	return v
}
