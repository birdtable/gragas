package coreapi

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// keptByLock has the release go on holding what the base's release holds of a
// locked rule's entry beside a rule apart from that one (docs/spec.md S8), and
// is what the release says of each. A locked rule on trial takes no active
// rule's statement out, which the release says too. A release doesn't record
// which statement stood in the base's own, so a lock of a layer below holds its
// rule's. book is the rulebook's own composed with the base.
func keptByLock(chain *model.Chain, book, base model.Book, under model.Chain) []project.Said {
	by := map[model.RuleID]string{}
	for _, k := range project.LockedRules(model.Pin{Rulebook: base.Identity.Name}, base, base.Rules, "") {
		by[k.Rule.ID] = k.Rulebook
	}
	active := map[model.RuleID]bool{}
	for _, r := range book.Rules {
		active[r.ID] = r.Status == model.Active
	}
	var out []project.Said
	say := func(line string) {
		out = append(out, func(say func(string) string) string { return say(line) })
	}
	for i, a := range chain.Apart {
		entry := model.Shown(a.Entry.Tool) + " " + model.Shown(a.Entry.Key)
		locks, trials, stand := lockedSides(a, by, active)
		for _, rule := range trials {
			say(fmt.Sprintf("%s: the release's preset leaves out what %s says, which the rulebook %s locks: the rule is on trial, and %s, active and apart from it, states the entry otherwise",
				entry, rule, model.Shown(by[rule]), strings.Join(stand, ", ")))
		}
		kept, locked := lockedSide(locks, by, base, under, a.Entry)
		if kept < 0 || a.Stands == kept+1 {
			continue
		}
		chain.Apart[i].Stands = kept + 1
		var left []string
		for n, refs := range a.Statements {
			for _, ref := range refs {
				if n != kept {
					left = append(left, string(ref.Rule))
				}
			}
		}
		say(fmt.Sprintf("%s: the release's preset holds what %s says, which the rulebook %s locks, and leaves out what %s says: a project's build writes that for a folder that follows that rule alone",
			entry, locked, model.Shown(by[locked]), strings.Join(left, ", ")))
	}
	return out
}

// lockedSides are the locked rules of each statement of a, by where the
// statement stands in a; apart from them, those of a statement that only rules
// on trial make while an active rule makes another, and the active rules.
func lockedSides(a model.Apart, by map[model.RuleID]string, active map[model.RuleID]bool) (locks map[int][]model.RuleID, trials []model.RuleID, stand []string) {
	made := func(refs []model.BindingRef) bool {
		return slices.ContainsFunc(refs, func(r model.BindingRef) bool { return active[r.Rule] })
	}
	anyActive := slices.ContainsFunc(a.Statements, made)
	locks = map[int][]model.RuleID{}
	for n, refs := range a.Statements {
		for _, ref := range refs {
			if active[ref.Rule] {
				stand = append(stand, string(ref.Rule))
			}
			switch {
			case by[ref.Rule] == "":
			case anyActive && !made(refs):
				trials = append(trials, ref.Rule)
			default:
				locks[n] = append(locks[n], ref.Rule)
			}
		}
	}
	return locks, trials, stand
}

// lockedSide is the one statement that a locked rule makes and base's release
// holds, by where it stands, and that rule; -1 where none does or two do.
func lockedSide(locks map[int][]model.RuleID, by map[model.RuleID]string, base model.Book, under model.Chain, at model.EntryRef) (int, model.RuleID) {
	kept, locked := -1, model.RuleID("")
	for _, n := range slices.Sorted(maps.Keys(locks)) {
		for _, rule := range locks[n] {
			if by[rule] != base.Identity.Name || stoodIn(base.Identity, under, at, rule) {
				if kept >= 0 {
					return -1, ""
				}
				kept, locked = n, rule
				break
			}
		}
	}
	return kept, locked
}

// stoodIn says whether chain, the base's own, holds the statement of rule at
// the entry: it has none apart from it, or rule's is the one that stands. The
// entry's target counts only for a tool whose preset is written by hand, as in
// conflictEntry.
func stoodIn(base model.RulebookIdentity, chain model.Chain, at model.EntryRef, rule model.RuleID) bool {
	byTarget := slices.Contains(base.HandWrittenPresets, at.Tool)
	for _, a := range chain.Apart {
		if a.Entry.Tool != at.Tool || a.Entry.Key != at.Key || byTarget && a.Entry.Target != at.Target {
			continue
		}
		for n, refs := range a.Statements {
			if slices.ContainsFunc(refs, func(r model.BindingRef) bool { return r.Rule == rule }) {
				return a.Stands == n+1
			}
		}
	}
	return true
}

// decisionFor is the decision in force that cites the binding of rule at the
// entry, "" for none.
func decisionFor(book model.Book, rule model.RuleID, at model.EntryRef) string {
	cites := string(rule) + " " + at.Tool + " " + at.Key
	for _, d := range book.Decisions {
		if d.SupersededBy == "" && d.Cites != nil && slices.ContainsFunc(d.Cites.Bindings, func(c string) bool {
			return strings.Join(strings.Fields(c), " ") == cites
		}) {
			return d.Slug
		}
	}
	return ""
}

// roundLocks says each way the lines of pin go round a rule the base locks.
func (b baseLocked) roundLocks(ctx context.Context, pin model.Pin) ([]model.Finding, error) {
	locked := project.LockedRules(pin, b.base, b.base.Rules, "")
	if len(locked) == 0 {
		return nil, nil
	}
	changes, err := project.Changes(b.file, pin.Changes, b.base.Rules, nil, nil, "")
	if err != nil {
		return nil, fmt.Errorf("read the changes on the base: %w", err)
	}
	ranks := newRankers(b.plugins, b.root).reading(b.base.Identity)
	ways := lockedWays{
		l: project.Loaded{PinPath: b.file, Pin: pin}, book: b.base, rulebook: true,
		take: pin.Take, changed: project.ChangedRules(changes, b.base.Rules), rank: ranks.of(ctx),
		asked: func(tool string) bool { return ranks.err == nil && !slices.Contains(ranks.unserved, tool) },
	}
	var out []model.Finding
	for _, k := range locked {
		for _, w := range slices.Concat(ways.left(k.Rule), ways.lowered(k.Rule), ways.loosened(k.Rule)) {
			out = append(out, model.Finding{Entity: string(k.Rule.ID), File: w.file, Line: w.line, Msg: fmt.Sprintf(
				"%s is locked by the rulebook %s, and %s: a rulebook's lines hold for good, and a line of allow opens a locked rule for a project, not for a rulebook, so %s",
				k.Rule.ID, model.Shown(k.Rulebook), w.how, w.fix)})
		}
	}
	// as in a project: a plugin that is missing or failed is said by the line it
	// could not rank
	answered := ranks.err == nil && len(ranks.unserved) == 0
	if err := ranks.close(); err != nil && answered {
		return nil, err
	}
	return out, nil
}

// lineOf is file, with line where there is one.
func lineOf(file string, line int) string {
	if line == 0 {
		return file
	}
	return fmt.Sprintf("%s:%d", file, line)
}
