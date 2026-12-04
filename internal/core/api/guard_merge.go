package coreapi

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

// merge judges a merge of theirs into ours. Every commit the
// merge brings in is judged first, each as its own commit was: a commit
// with one parent by its lines' commands replayed over that parent's tree,
// a merge commit by the three-way rule, and a commit with no parent from a
// tree with nothing in it. So no side's change passes for its own unless
// its own history records it, whatever made the commit: a stash, a clone
// with no hook, a commit made before the hook was. Then
// the merge itself is held to the three-way rule, which holds a line and
// its change together.
func (s *staged) merge(g model.Guard, ours, theirs string) (model.Guard, string, string, error) {
	commits, err := s.p.History.Commits(s.ctx, s.ask.Root, ours, theirs)
	if err != nil {
		return g, "", "", err
	}
	s.cache = newRevCache()
	defer func() { s.cache = nil }()
	for _, c := range commits {
		if cg, why, hint, err := s.broughtIn(c); why != "" || err != nil {
			if why != "" {
				why = "the merge brings in commit " + short(c.ID) + ", which is refused: " + why
			}
			return cg, why, hint, err
		}
	}
	return s.threeWay(g, ours, theirs)
}

// broughtIn judges one commit a merge brings in against its parents.
func (s *staged) broughtIn(c model.Commit) (model.Guard, string, string, error) {
	from := side{none: true}
	switch len(c.Parents) {
	case 0:
	case 1, 2:
		from = side{rev: c.Parents[0]}
	default:
		return model.Guard{}, fmt.Sprintf("it merges %d branches at once, and a merge is judged against one other side", len(c.Parents)), mergeOne, nil
	}
	t, g, why, hint, err := s.cache.open(s.ctx, s.p, s.ask, from, c.ID, broughtIn(c))
	if t == nil || why != "" || err != nil {
		return g, why, hint, err
	}
	if len(c.Parents) == 2 {
		return t.threeWay(g, c.Parents[0], c.Parents[1])
	}
	return t.replay(g)
}

// mergedFields refuses a lifecycle value the merge holds otherwise than the
// side that changed it since the merge base leaves it. Each value is held
// whole, key by key (lifecycle.Values): a rule either side added, each of
// its fields and each of its bindings by tool, target and key, each
// exclusion and each bindings/ record, never a sum of them such as a list's
// count. So two sides that change different bindings of one rule merge as
// their union, each side's history recording its own.
func (s *staged) mergedFields(g model.Guard, baseBook, theirBook model.Book) (model.Guard, string, string, error) {
	base, ours := lifecycle.Values(baseBook, shown), lifecycle.Values(s.before, shown)
	theirs, merged := lifecycle.Values(theirBook, shown), lifecycle.Values(s.after, shown)
	var keys []string
	for _, m := range []map[string]model.Guarded{base, ours, theirs, merged} {
		for k := range m {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		b, o, t, m := base[k].After, ours[k].After, theirs[k].After, merged[k].After
		v := firstHolding(k, merged, theirs, ours, base)
		why, hint := "", mergeFields
		addedTwice := base[v.Entity+"\x00slug"].After == "" && ours[v.Entity+"\x00slug"].After != "" &&
			theirs[v.Entity+"\x00slug"].After != "" && merged[v.Entity+"\x00slug"].After != ours[v.Entity+"\x00slug"].After
		switch {
		case addedTwice && renumberedBy(s.after, v.Entity) != "":
			// both sides' rule new made the slug from one id, as each took
			// the id: the load holds the later entry apart and names
			// gragas rule renumber, as it does the rule
			continue
		case addedTwice:
			v.Field, b, m = "slug", "", merged[v.Entity+"\x00slug"].After
			why = fmt.Sprintf("both sides add %s since the merge base, and the merge holds both: a slug is used once", v.Entity)
			hint = mergeDoubled
		case o != b && t != b && o != t:
			why = fmt.Sprintf("both sides change %s of %s since the merge base, %s to %s and the other side to %s: no line records the value a merge picks", v.Field, v.Entity, s.n.before, orNone(o), orNone(t))
			hint = mergeBoth
			if v.Entity == "exclusions.yaml" {
				// two branches took one number (A38): a hand renumber on
				// either is a change with no line, and no command removes
				// a record, so one side's change is dropped before merging
				hint = mergeTwice
			}
		case t != b && m != t:
			why = fmt.Sprintf("the merge leaves %s of %s at %s, and the other side's history leaves it at %s", v.Field, v.Entity, valueOr(m, b), orNone(t))
		case o != b && t == b && m != o:
			why = fmt.Sprintf("the merge leaves %s of %s at %s, and %s holds %s", v.Field, v.Entity, valueOr(m, b), s.n.before, orNone(o))
		case o == b && t == b && m != b:
			why = fmt.Sprintf("the merge changes %s of %s to %s, and neither side's history records it", v.Field, v.Entity, orNone(m))
		}
		if why != "" {
			cmd := lifecycle.BindingCommand(strings.TrimPrefix(v.Entity, "rule:"), v.Field, b, m)
			if cmd == "" {
				cmd = commandOf(baseBook, s.after, v)
			}
			g.Changes = append(g.Changes, model.Guarded{Entity: v.Entity, Field: v.Field, Before: b, After: m, Command: cmd})
			return g, why, hint, nil
		}
	}
	return g, "", "", s.ctx.Err()
}

// firstHolding is the entity and field key names, from the first of ms that
// holds it.
func firstHolding(k string, ms ...map[string]model.Guarded) model.Guarded {
	for _, m := range ms {
		if v, ok := m[k]; ok {
			return v
		}
	}
	return model.Guarded{}
}

// commandOf is the command GuardEdit names for v's change from before to
// after: the one of its entity and field, else of its entity, as a list's
// change is named whole; "" where it names none.
func commandOf(before, after model.Book, v model.Guarded) string {
	cs := lifecycle.GuardEdit(before, after, shown)
	for _, c := range cs {
		if c.Entity == v.Entity && c.Field == v.Field {
			return c.Command
		}
	}
	for _, c := range cs {
		if c.Entity == v.Entity {
			return c.Command
		}
	}
	return ""
}

// valueOr is the merge's value of a field, or "the merge base's value"
// where the merge leaves it as the merge base has it.
func valueOr(m, base string) string {
	if m == base {
		return "the merge base's value"
	}
	return orNone(m)
}

// orNone is a field's value as a refusal says it.
func orNone(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

// short is a commit's name as a refusal says it.
func short(id string) string { return id[:min(12, len(id))] }

// unrecorded judges a merge git commits with no conflict, as its
// pre-merge-commit hook meets it: git writes MERGE_HEAD only after the hook,
// so the other side cannot be named, and the merge cannot be held to the
// three-way rule. A merge that leaves every lifecycle value
// and history.jsonl as HEAD holds them lands no lifecycle change, and
// passes. Any other is refused: git then keeps the merge, and git commit
// runs the pre-commit hook, which judges it with its other side named.
func (s *staged) unrecorded(g model.Guard) (model.Guard, string, string, error) {
	before, after := lifecycle.Values(s.before, shown), lifecycle.Values(s.after, shown)
	same := bytes.Equal(s.headHist, s.staging) && len(before) == len(after)
	for k, v := range before {
		same = same && after[k] == v
	}
	if same {
		return g, "", "", s.ctx.Err()
	}
	return g, "git runs the pre-merge-commit hook before it records the merge, so a merge that changes the rulebook's lifecycle data or its history cannot be judged here. git keeps the merge, and the pre-commit hook judges it when it is committed", mergeCommit, nil
}
