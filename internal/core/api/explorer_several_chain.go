package coreapi

// The standing of a page over several rulebooks: each release's own chain at
// its own root, with the ids as the join writes them. No conflict is worked
// out across rulebooks: the project skips a side of one, or has none.

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// severalChain is the joined book, told as a book is for its chain, and the
// conflicts of the chain of each release of got, a conflict two releases hold
// alike once. root is the project's.
func severalChain(ctx context.Context, p port.Ports, root model.Root, got *pinnedRelease, book model.Book) (model.Book, model.Chain, error) {
	rk := newRankers(p.Plugins, root).reading(book.Identity)
	told := rk.told(ctx, book)
	if err := rk.close(); err != nil {
		if _, unserved := errors.AsType[*UnservedTools](err); !unserved {
			return model.Book{}, model.Chain{}, err
		}
	}
	joined := make(map[model.RuleID]model.Rule, len(told.Rules))
	for _, r := range told.Rules {
		joined[r.ID] = r
	}
	id := joinedIDs(*got)
	var out model.Chain
	for i, e := range got.entries {
		own, chain, err := presetChain(ctx, p, e.held.Root, e.book())
		if err != nil {
			return model.Book{}, model.Chain{}, err
		}
		for _, c := range asJoined(chain.Conflicts, own, func(rule model.RuleID) model.RuleID { return id(i, rule) }, joined) {
			if !slices.ContainsFunc(out.Conflicts, func(was model.Conflict) bool { return sameSides(was, c) }) {
				out.Conflicts = append(out.Conflicts, c)
			}
		}
	}
	return told, out, nil
}

// asJoined is the conflicts of the book own of one release, each rule and
// binding as the join writes it: written gives a rule's id there, and joined
// holds the join's rules by id.
func asJoined(conflicts []model.Conflict, own model.Book, written func(model.RuleID) model.RuleID, joined map[model.RuleID]model.Rule) []model.Conflict {
	refs := map[model.BindingRef]model.BindingRef{}
	ids := map[model.RuleID]model.RuleID{}
	for _, r := range own.Rules {
		j, held := joined[written(r.ID)]
		if !held {
			continue
		}
		ids[r.ID] = j.ID
		for i, b := range r.Bindings[:min(len(r.Bindings), len(j.Bindings))] {
			refs[b.Ref(r.ID)] = j.Bindings[i].Ref(j.ID)
		}
	}
	out := slices.Clone(conflicts)
	for i := range out {
		out[i].Winner, out[i].TrialNamed = ids[out[i].Winner], ids[out[i].TrialNamed]
		out[i].Sides = slices.Clone(out[i].Sides)
		for k := range out[i].Sides {
			s := &out[i].Sides[k]
			s.Ref, s.Rule = refs[s.Ref], ids[s.Rule]
		}
	}
	return out
}

// sameSides is whether a and b are of the same bindings.
func sameSides(a, b model.Conflict) bool {
	return slices.EqualFunc(a.Sides, b.Sides, func(x, y model.ConflictSide) bool { return x.Ref == y.Ref })
}
