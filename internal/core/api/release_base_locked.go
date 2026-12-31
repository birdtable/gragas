package coreapi

// A rulebook on a base is held to the base's lock and require as a project is
// (docs/spec.md S77): its lines on the base's rules are read as a pin's.

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// baseLocked is a rulebook's lines on its base, the rulebook.json at file, and
// the base they are held to, by name.
type baseLocked struct {
	plugins port.Plugins
	root    model.Root
	file    string
	lines   project.BaseLines
	name    string
	base    model.Book
}

// linesHeldToBase says of the lines of b each that goes round a rule the base
// locks, or lacks a field the base requires. No line of allow is read: it has a last day,
// and a rulebook's lines hold for good.
func linesHeldToBase(ctx context.Context, b baseLocked) ([]model.Finding, error) {
	// with no name and no day, no line of allow opens anything
	pin := model.Pin{Rulebook: b.name, Take: b.lines.Take, Skips: b.lines.Skips, Levels: b.lines.Levels, Changes: b.lines.Changes}
	out, err := b.roundLocks(ctx, pin)
	if err != nil {
		return nil, err
	}
	l := project.Loaded{PinPath: b.file, Pin: pin}
	for _, k := range askedLines(l, project.AskingOf(pin, b.base)) {
		for _, a := range k.asked {
			if k.has.Of(a.Field) == "" {
				out = append(out, model.Finding{Entity: k.entity, File: k.file, Line: k.line, Msg: fmt.Sprintf(
					"%s holds no %s, which %s for: write %s on that line, or take the line out", k.entity, a.Field, a.By(), a.Field)})
			}
		}
	}
	return out, nil
}

// refusedBroken is found as the refusal of a command that reads the rulebook over
// its base, nil for none. check lists them as findings instead.
func refusedBroken(found []model.Finding) error {
	if len(found) == 0 {
		return nil
	}
	said := make([]string, len(found))
	for i, f := range found {
		said[i] = lineOf(f.File, f.Line) + ": " + f.Msg
	}
	return &ParentError{Msg: strings.Join(said, "\n")}
}

// ownHeldToBase is what check finds of the rulebook whose own files loaded as
// own, against its base, and with a lock or an allow of no own rule
// what the load over the base finds. The base is read where something of the
// rulebook could go round it: a line on its rules, a lock or an allow of no own
// rule, or an own rule related to a rule that isn't among its own. A rulebook
// with none of these is checked with no release of its base read.
func ownHeldToBase(ctx context.Context, p port.Ports, rs Releases, root model.Root, namesFile string, own BookReport) ([]model.Finding, error) {
	file := path.Join(own.Dir, format.RulebookFile)
	data, err := p.Tree.ReadWithin(root, file, contract.MaxDocument, port.SoleName)
	if err != nil {
		return nil, nil // the load of the rulebook says why
	}
	lines, err := project.ParseBaseLines(p.FileNames, file, data)
	if err != nil {
		return nil, fmt.Errorf("read the lines on the base: %w", err)
	}
	unheld, outside := namesNoOwnRule(own.Book), relatesOutside(own.Book)
	if len(lines.Take)+len(lines.Skips)+len(lines.Levels)+len(lines.Changes) == 0 && !unheld && !outside {
		return nil, nil
	}
	on, err := linesOnBase(ctx, p, rs, root, own.Dir)
	if on == nil || err != nil {
		return nil, err
	}
	out, err := linesHeldToBase(ctx, on.locked(p, root))
	if err != nil {
		return nil, err
	}
	out = append(out, idleWords(file, lines.Changes)...)
	if !unheld && !outside {
		return out, nil
	}
	over, _, _, err := overBase(ctx, p, rs, root)
	if err != nil {
		return nil, err
	}
	rep, v, err := validated(ctx, p, root, namesFile, rs, func() (port.Ports, error) { return over, nil })
	if err != nil {
		return nil, err
	}
	// the load over the base judges which rules a lock and an allow name, as
	// validate does
	// a load that is refused holds no rule to judge, so it says why itself
	if unheld || rep.Refused {
		out = append(out, v.Findings...)
	}
	if outside {
		won, err := wonOverLocks(ctx, p.Plugins, root, rep.Book, on.base.whole.Unshown())
		if err != nil {
			return nil, err
		}
		out = append(out, won...)
	}
	return out, nil
}

// idleWords says each sentence, reason_text, examples or by that a line of
// change on the base gives: a release over a base takes only the line's value,
// so they do nothing. A line that gives no value is left with nothing without
// them, which no line may be.
func idleWords(file string, changes []model.PinChange) []model.Finding {
	var out []model.Finding
	say := func(k model.PinChange, field string) {
		taken := field
		if k.Value == nil {
			taken = "the line"
		}
		out = append(out, model.Finding{Entity: model.Shown(k.Rule), File: file, Line: k.Line, Msg: fmt.Sprintf(
			"the line of change of %s holds %s, which does nothing in a rulebook over a base: take %s out",
			model.Shown(k.Rule), field, taken)})
	}
	for _, k := range changes {
		if k.Sentence != "" {
			say(k, "sentence")
		}
		if k.ReasonText != "" {
			say(k, "reason_text")
		}
		if k.Examples != nil {
			say(k, "examples")
		}
		if k.By != nil {
			say(k, "by")
		}
	}
	return out
}

// namesNoOwnRule says whether a lock of book, its own files alone, names no
// rule in force of its own, or a line of allow opens none of those it locks.
func namesNoOwnRule(book model.Book) bool {
	own := func(rule string, lock []string) bool {
		pin := model.Pin{Rulebook: book.Identity.Name}
		at := model.Book{Identity: model.RulebookIdentity{Lock: lock}}
		return slices.ContainsFunc(project.LockedRules(pin, at, book.Rules, ""), func(k project.Locked) bool {
			return rule == "" || string(k.Rule.ID) == rule
		})
	}
	return slices.ContainsFunc(book.Identity.Lock, func(e string) bool { return !own("", []string{e}) }) ||
		slices.ContainsFunc(book.Identity.Allow, func(a model.Allow) bool { return !own(a.Rule, book.Identity.Lock) })
}

// relatesOutside says whether a rule of book, its own files alone, is related
// in any way to a rule that is not there.
func relatesOutside(book model.Book) bool {
	own := map[model.RuleID]bool{}
	for _, r := range book.Rules {
		own[r.ID] = true
	}
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool {
		rel := r.Relations
		return rel != nil && slices.ContainsFunc(slices.Concat(rel.Relates, rel.Conflicts, rel.Depends, rel.Covers),
			func(o model.RuleID) bool { return !own[o] })
	})
}

// wonOverLocks says each tool entry of a rule the base locks that a decision
// gives another rule of book, the rulebook over the base, with a statement the
// plugin can't say is as strict: the locked rule stays and its check is gone.
func wonOverLocks(ctx context.Context, plugins port.Plugins, root model.Root, book, base model.Book) ([]model.Finding, error) {
	by := map[model.RuleID]string{}
	for _, k := range project.LockedRules(model.Pin{Rulebook: base.Identity.Name}, base, base.Rules, "") {
		by[k.Rule.ID] = k.Rulebook
	}
	if len(by) == 0 {
		return nil, nil
	}
	ranks := newRankers(plugins, root).reading(base.Identity)
	rank := ranks.of(ctx)
	// what the base gave a rule of its own stands
	before := map[model.EntryRef]model.RuleID{}
	for _, c := range link.Conflicts(base, rank) {
		before[conflictEntry(base, c)] = c.Winner
	}
	var out []model.Finding
	for _, c := range link.Conflicts(book, rank) {
		if c.Winner != "" && before[conflictEntry(book, c)] != c.Winner {
			out = append(out, looserThanLocked(book, base, c, rank(c.Entry.Tool), by)...)
		}
	}
	// as in roundLocks: a plugin that is missing or failed leaves its values
	// unranked, which is said above
	answered := ranks.err == nil && len(ranks.unserved) == 0
	if err := ranks.close(); err != nil && answered {
		return nil, err
	}
	return out, nil
}

// conflictEntry is the entry of c, with its target only where the tool's preset is
// written by hand: a plugin writes one value of a key, whatever targets name it.
func conflictEntry(book model.Book, c model.Conflict) model.EntryRef {
	at := c.Entry
	if !slices.Contains(book.Identity.HandWrittenPresets, at.Tool) {
		at.Target = ""
	}
	return at
}

// looserThanLocked says each side of c that the base locks, by the rulebook
// by names, and whose statement the winner's is not as strict as under r.
func looserThanLocked(book, base model.Book, c model.Conflict, r link.Rank, by map[model.RuleID]string) []model.Finding {
	at := conflictEntry(book, c)
	won := statedBy(book, c.Winner, at)
	// looser says whether a statement of the winner is not as strict as was
	looser := func(was model.Binding) bool {
		return slices.ContainsFunc(won, func(now model.Binding) bool {
			next := was
			next.Value, next.Options, next.Severity, next.Owner = now.Value, now.Options, now.Severity, now.Owner
			_, against := link.Tighten(r, was, next)
			return against != nil
		})
	}
	var out []model.Finding
	// a rule that states the entry at two targets is two sides
	said := map[model.RuleID]bool{c.Winner: true}
	for _, side := range c.Sides {
		if said[side.Rule] || by[side.Rule] == "" || !slices.ContainsFunc(statedBy(base, side.Rule, at), looser) {
			continue
		}
		said[side.Rule] = true
		decision := decisionFor(book, c.Winner, c.Entry)
		out = append(out, model.Finding{Entity: string(side.Rule), Msg: fmt.Sprintf(
			"%s is locked by the rulebook %s, and the rule %s wins %s %s over it by the decision %s with a statement that is not as strict, or that nobody can rank: take that decision out, or state the entry in %s as strictly",
			side.Rule, model.Shown(by[side.Rule]), c.Winner, model.Shown(c.Entry.Tool), model.Shown(c.Entry.Key), model.Shown(decision), c.Winner)})
	}
	return out
}

// statedBy are the bindings of rule at the entry in book, at any target
// where at names none.
func statedBy(book model.Book, rule model.RuleID, at model.EntryRef) []model.Binding {
	var out []model.Binding
	for _, r := range book.Rules {
		if r.ID != rule {
			continue
		}
		for _, b := range r.Bindings {
			if b.Tool == at.Tool && b.Key == at.Key && (at.Target == "" || b.Target == at.Target) {
				out = append(out, b)
			}
		}
	}
	return out
}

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
