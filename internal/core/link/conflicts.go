package link

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// ChainOf is the resolved chain of the rulebook (S8, S32), the one reading of
// it that its check, its presets and its release share: its entry conflicts,
// and the bindings a tighter one replaces.
//
// A conflict is a tool entry that two or more bindings name with different
// values or severity, or with options that do not join (JoinOptions), in the order the entries first appear in the
// rules. A preset holds one entry of a key, so the bindings of a key are one
// entry whatever target each names; only a tool the identity lists in
// hand_written_presets, whose owners write its settings themselves, is judged
// by target. The same entry
// with the same value held by two rules is the many-to-many case and is not a
// conflict. Values are compared through the rank op of the plugin that serves
// the tool, so two spellings it reads as one value,
// off among them, are the same value; options whole, but where the plugin names
// an option under members_add, whose members join by name, a trial rule's too;
// severity as the engine's.
//
// Only the bindings of rules that hold, status active or trial, at rung 0 to 5
// are compared: a proposed or retired rule holds no entry, and a rung-6
// binding names a review question and no tool entry.
//
// Across a chain, a binding that tightens a rule of the parent or of an import
// (Binding.Tightens) wins over that rule's binding where it is tighter by S70's
// words: a stricter value by the plugin's rank or a stricter severity, with
// the same options and nothing looser (options carry no word).
// One that gives an owner its parent does not is never tighter, and is in
// conflict with it though they state the entry alike, with no winner.
// Where it is not tighter, the two stay in conflict and the importer resolves.
// So do a trial rule's binding and the active rule's it tightens: a trial takes
// no active check's place.
//
// A conflict is resolved, and has a Winner, when a rule that is one of its
// sides declares a conflicts relation with another side (or is named by one)
// and a decision not since superseded cites the winning rule's binding on the
// entry. A trial rule wins over no active rule: a decision that names one leaves
// the conflict open. gragas never picks a winner itself: with no such decision the
// conflict is open and blocks each of its bindings. Which of them the presets
// hold is each side's Ships.
//
// Two rules that each apply somewhere the other doesn't, by their parts, kinds
// and tags and what those imply, are no conflict where nothing settles them:
// the entry is in Apart, and each project's build writes the statement of the
// rule it follows. A statement only trial rules hold gives way to one an active
// rule holds, in the release and in a folder that follows both.
//
// rank answers the Rank of a tool's plugin; nil, or a nil Rank, ranks none.
func ChainOf(book model.Book, rank func(tool string) Rank) model.Chain {
	order, groups := holders(book)
	var out model.Chain
	for _, ref := range order {
		var r Rank
		if rank != nil {
			r = asksOnce(rank(ref.Tool))
		}
		live, gone := splitTightened(r, groups[ref])
		for _, h := range gone {
			out.Tightened = append(out.Tightened, h.ref())
		}
		c, ok := conflictOf(book, live, r)
		if !ok {
			continue
		}
		// a pair a decision settles, or one that gives an owner, stays
		if c.Winner == "" && c.TrialNamed == "" && !slices.Contains(c.Differs, model.DiffOwner) {
			if apart, ok := apartStatements(book, live, r); ok {
				apart.Entry = c.Entry
				out.Apart = append(out.Apart, apart)
				continue
			}
		}
		out.Conflicts = append(out.Conflicts, c)
	}
	return out
}

// asksOnce is r, asked once of each pair: what stands a conflict aside reads
// the values the conflict already had ranked. A nil r stays nil.
func asksOnce(r Rank) Rank {
	if r == nil {
		return nil
	}
	said := map[string]plugin.Word{}
	return func(key string, preset, found canon.Value) plugin.Word {
		at := stable([]any{key, preset, found})
		word, ok := said[at]
		if !ok {
			word = r(key, preset, found)
			said[at] = word
		}
		return word
	}
}

// Conflicts is the entry conflicts of ChainOf.
func Conflicts(book model.Book, rank func(tool string) Rank) []model.Conflict {
	return ChainOf(book, rank).Conflicts
}

// held is a binding with the rule that holds it.
type held struct {
	rule model.Rule
	b    model.Binding
}

func (h held) binding() model.Binding { return h.b }

func (h held) ref() model.BindingRef { return h.b.Ref(h.rule.ID) }

func (h held) trial() bool { return h.rule.Status == model.Trial }

// holders is the entries the rules hold, in the order they first appear, each
// with its bindings in the order of the rules: only the bindings of an active or
// trial rule, at rung 0 to 5. An entry has no target where a preset holds one of
// it for them all, which is every tool that is not hand-written.
func holders(book model.Book) ([]model.EntryRef, map[model.EntryRef][]held) {
	var order []model.EntryRef
	groups := map[model.EntryRef][]held{}
	for _, r := range book.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		for _, b := range r.Bindings {
			if b.Rung >= model.MaxRung {
				continue
			}
			ref := model.EntryRef{Tool: b.Tool, Key: b.Key}
			if slices.Contains(book.Identity.HandWrittenPresets, b.Tool) {
				ref.Target = b.Target
			}
			if _, ok := groups[ref]; !ok {
				order = append(order, ref)
			}
			groups[ref] = append(groups[ref], held{r, b})
		}
	}
	return order, groups
}

// splitTightened is the bindings that stand, and those that a binding of a
// child tightens at the same target: the child's wins over each (S70), but a
// trial rule's never over an active rule's.
func splitTightened(r Rank, hs []held) (live, tightened []held) {
	gone := make([]bool, len(hs))
	for i, c := range hs {
		if c.b.Tightens == "" {
			continue
		}
		for j, p := range hs {
			if i != j && p.rule.ID == c.b.Tightens && p.b.Target == c.b.Target && (p.trial() || !c.trial()) && tightensBinding(r, c.b, p.b) {
				gone[j] = true
			}
		}
	}
	for i, h := range hs {
		if gone[i] {
			tightened = append(tightened, h)
		} else {
			live = append(live, h)
		}
	}
	return live, tightened
}

// conflictOf is the conflict the bindings of one entry make, if they make one:
// two or more that differ in value, options, severity or owner.
func conflictOf(book model.Book, hs []held, r Rank) (model.Conflict, bool) {
	if len(hs) < 2 {
		return model.Conflict{}, false
	}
	first := hs[0].b
	c := model.Conflict{Entry: model.EntryRef{Tool: first.Tool, Target: first.Target, Key: first.Key}}
	for _, aspect := range []string{model.DiffValue, model.DiffOptions, model.DiffSeverity} {
		differs := aspect != model.DiffOptions && aspectDiffers(r, aspect, hs, held.binding)
		if aspect == model.DiffOptions {
			differs = optionsDiffer(hs) || childChangesOptions(r, hs)
		}
		if differs {
			c.Differs = append(c.Differs, aspect)
		}
	}
	owned := childAddsOwner(hs)
	if owned {
		c.Differs = append(c.Differs, model.DiffOwner)
	}
	if len(c.Differs) == 0 {
		return model.Conflict{}, false
	}
	// no decision gives a parent's ban a place its own binding does not
	if !owned {
		c.Winner, c.TrialNamed = winner(book, c.Entry, hs, r)
	}
	stands := standing(hs, c.Winner, r)
	for _, h := range hs {
		s := model.ConflictSide{
			Ref: h.ref(), Ships: len(stands) > 0 && sameVerdict(r, stands[0], h) && addsNothing(stands, h),
			Rule: h.rule.ID, Value: h.b.Value, Options: h.b.Options, Severity: h.b.Severity,
		}
		if h.b.Target != first.Target {
			s.Target = h.b.Target
		}
		c.Sides = append(c.Sides, s)
	}
	return c, true
}

// childChangesOptions is whether a binding that tightens another rule's at its
// target holds other options than it: a tightening leaves them as they are
// (S70), so theirs are never joined.
func childChangesOptions(r Rank, hs []held) bool {
	return slices.ContainsFunc(hs, func(c held) bool {
		return slices.ContainsFunc(hs, func(p held) bool {
			return p.rule.ID == c.b.Tightens && p.b.Target == c.b.Target && !sameAspect(r, model.DiffOptions, p.b, c.b)
		})
	})
}

// childAddsOwner is whether a binding of the entry gives an owner the binding
// it tightens, at its target, does not.
func childAddsOwner(hs []held) bool {
	return slices.ContainsFunc(hs, func(c held) bool {
		return slices.ContainsFunc(hs, func(p held) bool {
			return p.rule.ID == c.b.Tightens && p.b.Target == c.b.Target && addsOwner(p.b, c.b)
		})
	})
}

// standing are the bindings whose one statement the presets hold of a conflict:
// the winner's, or, with none, the active rules' where they agree, for only a
// trial rule states the entry otherwise. None is a conflict the presets hold
// nothing of.
func standing(hs []held, winner model.RuleID, r Rank) []held {
	stands := having(hs, func(h held) bool { return h.rule.ID == winner })
	if winner == "" {
		stands = having(hs, func(h held) bool { return !h.trial() })
	}
	if !agree(r, stands) {
		return nil
	}
	return stands
}

// having are the bindings that is says yes to.
func having(hs []held, is func(held) bool) []held {
	return slices.DeleteFunc(slices.Clone(hs), func(h held) bool { return !is(h) })
}

// agree is whether the bindings all state the entry alike.
func agree(r Rank, hs []held) bool {
	_, ok := joinOf(hs)
	return ok && !slices.ContainsFunc(hs, func(h held) bool { return !sameVerdict(r, hs[0], h) })
}

// sameVerdict is whether the bindings are the same in value and severity.
func sameVerdict(r Rank, a, b held) bool {
	return sameAspect(r, model.DiffValue, a.b, b.b) && sameAspect(r, model.DiffSeverity, a.b, b.b)
}

// aspectDiffers says whether any two of the bindings differ in the aspect.
func aspectDiffers[T any](r Rank, aspect string, hs []T, of func(T) model.Binding) bool {
	for i := 1; i < len(hs); i++ {
		if !sameAspect(r, aspect, of(hs[0]), of(hs[i])) {
			return true
		}
	}
	return false
}

// sameAspect is whether a and b, at one entry, are the same in the aspect: a
// value the plugin ranks the same, the same options, the same severity.
func sameAspect(r Rank, aspect string, a, b model.Binding) bool {
	switch aspect {
	case model.DiffValue:
		return rankOf(r, a.Key, a.Value, b.Value) == plugin.WordSame
	case model.DiffOptions:
		return stable(a.Options) == stable(b.Options)
	}
	return a.Severity == b.Severity
}

// tightensBinding is whether the child's binding is the parent's tightened and
// nothing looser (S70): each of value, options and severity the same or
// tighter, at least one not the same, and no owner added or changed.
func tightensBinding(r Rank, child, parent model.Binding) bool {
	if addsOwner(parent, child) {
		return false
	}
	if sameAspect(r, model.DiffValue, child, parent) && sameAspect(r, model.DiffOptions, child, parent) &&
		sameAspect(r, model.DiffSeverity, child, parent) {
		return false
	}
	return valueNotLooser(r, child.Key, child.Value, parent.Value) &&
		severityRank(child.Severity) >= severityRank(parent.Severity) &&
		sameAspect(r, model.DiffOptions, child, parent)
}

// winner is the rule a decision names as the winner of the conflict, or "":
// a rule of the conflict declares a conflicts relation with another rule of it,
// and a decision not superseded cites the winner's binding on the entry as
// "<rule id> <tool> <key>". One winner only; two named is no decision, and nor
// is one whose own bindings state the entry two ways. A trial rule named while
// an active rule holds the entry is no winner either, and is the trial answered:
// a trial takes no active check away (S8).
func winner(book model.Book, ref model.EntryRef, hs []held, r Rank) (won, trial model.RuleID) {
	ids := make([]model.RuleID, len(hs))
	for i, h := range hs {
		ids[i] = h.rule.ID
	}
	if !declaresConflict(book, ids) {
		return "", ""
	}
	named := namedWinners(book, ref, ids)
	if len(named) != 1 {
		return "", ""
	}
	its := having(hs, func(h held) bool { return h.rule.ID == named[0] })
	if !agree(r, its) {
		return "", ""
	}
	if its[0].trial() && slices.ContainsFunc(hs, func(h held) bool { return !h.trial() }) {
		return "", named[0]
	}
	return named[0], ""
}

// declaresConflict is whether one of the rules declares a conflicts relation
// with another of them.
func declaresConflict(book model.Book, ids []model.RuleID) bool {
	for _, r := range book.Rules {
		if r.Relations == nil || !slices.Contains(ids, r.ID) {
			continue
		}
		if slices.ContainsFunc(r.Relations.Conflicts, func(o model.RuleID) bool { return o != r.ID && slices.Contains(ids, o) }) {
			return true
		}
	}
	return false
}

// namedWinners are the rules of ids whose binding on the entry a decision, not
// superseded, cites.
func namedWinners(book model.Book, ref model.EntryRef, ids []model.RuleID) []model.RuleID {
	var named []model.RuleID
	for _, d := range book.Decisions {
		if d.SupersededBy != "" || d.Cites == nil {
			continue
		}
		for _, c := range d.Cites.Bindings {
			f := strings.Fields(c)
			if len(f) != 3 || f[1] != ref.Tool || f[2] != ref.Key {
				continue
			}
			if id := model.RuleID(f[0]); slices.Contains(ids, id) && !slices.Contains(named, id) {
				named = append(named, id)
			}
		}
	}
	return named
}
