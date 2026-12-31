package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ownConflicts is the first entry conflict (S8) of joined, the rulebook with
// the project's own rules in it, that an own rule takes part in, among the
// rules a project that declares tags follows. A conflict between two rules of
// the rulebook is not the project's to mend, and a trial rule of the rulebook
// gives way to an active own rule, as it does in the build. Lists that
// join are no conflict, and no plugin is opened where an own rule shares no
// key of a tool.
func ownConflicts(ctx context.Context, p port.Ports, root model.Root, tags []string, joined model.Book) error {
	followed := followedBy([]unit{{scope: project.DeclaredScope(joined, tags)}})
	met := joined
	met.Rules = slices.DeleteFunc(slices.Clone(joined.Rules), func(r model.Rule) bool { return !followed(r) })
	shared := keysShared(met)
	if len(shared.Rules) == 0 {
		return nil
	}
	rk := newRankers(p.Plugins, root).reading(joined.Identity)
	conflicts := link.Conflicts(rk.told(ctx, shared), rk.of(ctx))
	if err := rk.close(); err != nil {
		return err
	}
	own := map[model.RuleID]bool{}
	for _, r := range joined.Rules {
		own[r.ID] = r.Own
	}
	for _, c := range conflicts {
		if slices.ContainsFunc(c.Sides, func(s model.ConflictSide) bool { return own[s.Rule] }) {
			differs := &ownConflict{said: fmt.Sprintf("%s: give your rule the same %s, make it the stricter one with tightens, or take the other out with replaces",
				link.ConflictLine(c), strings.Join(c.Differs, " and "))}
			for _, s := range c.Sides {
				if !own[s.Rule] {
					differs.others = append(differs.others, s.Rule)
				}
			}
			return differs
		}
	}
	return nil
}

// ownConflict is an own rule set differently by the rules others.
type ownConflict struct {
	others []model.RuleID
	said   string
}

func (e *ownConflict) Error() string { return e.said }

// inOneCommit adds to err, a refused upgrade from the release from, where an
// own rule differs from a rule that release lacks: a replaces of such a rule
// is refused until the upgrade is made.
func inOneCommit(err error, from model.Book) error {
	differs, ok := errors.AsType[*ownConflict](err)
	if !ok || !slices.ContainsFunc(differs.others, func(id model.RuleID) bool {
		return !slices.ContainsFunc(from.Rules, func(r model.Rule) bool { return r.ID == id })
	}) {
		return err
	}
	return fmt.Errorf("%w; a replaces of a rule new in this release goes in one commit with the upgrade, as check refuses it before", err)
}

// keysShared is b with only the bindings on a key of a tool that an own rule
// and one more binding hold, and only the rules that keep one.
func keysShared(b model.Book) model.Book {
	type key struct{ tool, key string }
	held, owned, active := map[key]int{}, map[key]bool{}, map[key]bool{}
	for _, r := range b.Rules {
		for _, x := range r.Bindings {
			k := key{x.Tool, x.Key}
			held[k]++
			owned[k] = owned[k] || r.Own
			active[k] = active[k] || r.Own && r.Status == model.Active
		}
	}
	// An own rule applies wherever a rule of the rulebook does, so its part is
	// no need of it: without this the two are never held in one place, and no
	// pair of them is a conflict.
	out := b
	out.Rules, out.Vocabulary.Tags = nil, slices.Clone(b.Vocabulary.Tags)
	for _, r := range b.Rules {
		if r.Own {
			part, _, _ := strings.Cut(string(r.ID), ".")
			out.Vocabulary.Tags = append(out.Vocabulary.Tags, model.VocabularyTag{Dimension: model.PartDimension, ID: part, Implies: []string{model.BaseLayer}})
		}
		r.Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), func(x model.Binding) bool {
			k := key{x.Tool, x.Key}
			return !owned[k] || held[k] < 2 || !r.Own && r.Status == model.Trial && active[k]
		})
		if len(r.Bindings) > 0 {
			out.Rules = append(out.Rules, r)
		}
	}
	return out
}
