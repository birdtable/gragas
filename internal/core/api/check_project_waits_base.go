package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// leftRowsHeld holds the rows of rules the pin does not follow now. A row is
// right only where an upgrade could have written it, and one writes rows of
// the rules the pin follows and of no other. So a row the merge base's lock
// has just so stands; one of a rule the merge base's pin follows, in the
// release it held or in the lock's, holds what that release has under that
// pin; and any other is a finding.
func (c *placedCheck) leftRowsHeld(ctx context.Context, p port.Ports, file string, l leftRowsOf) ([]model.GateFinding, error) {
	came := arrivedRules(l.old, l.is)
	// the base's rows under the ids their rules have now; an id another rulebook brought is another rule
	had := map[project.WaitEntry]model.LockWait{}
	for _, w := range l.was {
		for _, id := range idsOf(l.renamed, w.Rule) {
			if at := waitEntryOf(w); !came[id] {
				at.Rule = id
				had[at] = w
			}
		}
	}
	rows := slices.DeleteFunc(slices.Clone(l.rows), func(w model.LockWait) bool {
		row, ok := had[waitEntryOf(w)]
		return ok && sameHeld(row.Held, w.Held) && row.Since == w.Since
	})
	if len(rows) == 0 {
		return nil, nil
	}
	pin, err := c.pinAtBase(ctx, p.FileNames)
	if err != nil {
		return nil, err
	}
	follows := func(book model.Book, rules []model.Rule) ([]unit, []plugin.RuleLeftOut, []model.Rule) {
		return c.underPin(pin, book, rules)
	}
	units, leftOut, followedThen := follows(l.from[0], l.old)
	_, _, followedSince := follows(c.in.book, l.is)
	written := map[model.RuleID]bool{}
	for _, r := range followedThen {
		for _, id := range idsOf(l.renamed, r.ID) {
			written[id] = true
		}
	}
	for _, r := range followedSince {
		written[r.ID] = true
	}
	var out []model.GateFinding
	var held []model.LockWait
	for _, w := range rows {
		if written[w.Rule] {
			held = append(held, w)
			continue
		}
		out = append(out, waitFinding(file, w, "and the pin follows the rule neither now nor at the merge base, so no upgrade writes such a row: take it out of the lock"))
	}
	if len(held) == 0 {
		return out, nil
	}
	var readings []releaseReading
	for _, book := range l.from {
		readings = append(readings, releaseReading{book: book, leftOut: leftOut, units: units})
	}
	before, err := l.read.ofEach(ctx, readings, l.old, l.pinned)
	if err != nil {
		return out, err
	}
	base := rowsByEntry(renamedRows(l.was, l.renamed, l.old, followedThen, arrivedRules(l.old, l.is)))
	return append(out, waitsOver(file, base, before, held)...), nil
}

// underPin are the units, what is left out and the rules of rules followed, as
// pin has them for book.
func (c *placedCheck) underPin(pin model.Pin, book model.Book, rules []model.Rule) ([]unit, []plugin.RuleLeftOut, []model.Rule) {
	at := c.l
	at.Pin = pin
	declared := scopedBy(c.declared, project.ScopeFrom(pin.Tags).Implying(project.ImplicationsOf(c.in.book.Vocabulary)))
	take := project.TakeOf(pin, book.Rules)
	units := underTake(declared, at, book.Rules)
	out := pinLeftOut(book, c.l.Folder, take, project.LineSkips(take, pin.Skips, book.Rules), dateOf(c.ask.Today))
	return units, out, followedOld(rules, out, units)
}

// scopedBy are units with the tags, and where no manifest narrows one the parts
// and the kinds, of pin, the scope another pin declares.
func scopedBy(units []unit, pin project.Scope) []unit {
	out := slices.Clone(units)
	for i := range out {
		if out[i].scope.Manifest == "" {
			out[i].scope = pin
			continue
		}
		out[i].scope.Tags = pin.Tags
	}
	return out
}

// baseBooks is the release the merge base's lock holds, as pins settle it: whole
// are the merge base's pin's and, after it, today's, lined the merge base's and,
// after it, the merge base's with today's lines that choose.
type baseBooks struct{ whole, lined []model.Book }

// settledAtBase is book, the release the merge base's lock holds, with each
// setting two rulebooks give two ways as a pin answers it, and the merge base's
// pin where one had to be read. An upgrade reads today's once a line is written
// before the move; where a pin answers it not at all, its reading is not there.
func (c *placedCheck) settledAtBase(ctx context.Context, names port.FileNames, at project.Loaded, book model.Book) (baseBooks, *model.Pin, error) {
	alone := baseBooks{whole: []model.Book{book}, lined: []model.Book{book}}
	if !slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return len(r.Books) > 0 }) {
		return alone, nil, nil
	}
	p := port.Ports{Plugins: c.ask.Plugins.Plugins}
	pin, err := c.pinAtBase(ctx, names)
	if err != nil {
		// a release that sets nothing two ways is whole with no pin to settle it
		if two, unread := setTwoWays(ctx, p, at.Root, book); unread == nil && !two {
			return alone, nil, nil
		}
		return baseBooks{}, nil, err
	}
	// each pin whole: a line one of them lacks leaves nothing out of the other
	then := at
	then.Pin = pin
	base, _, _, err := booksAgree(ctx, p, then, dateOf(c.ask.Today), book)
	if err != nil {
		return baseBooks{}, nil, fmt.Errorf("the release of the merge base: %w", err)
	}
	out := baseBooks{whole: []model.Book{base}, lined: []model.Book{base}}
	// today's pairs may name what the merge base's release lacks
	paired, unpaired := project.PairedWhere(book, at.Pin.Same), at
	unpaired.Pin.Same = nil
	if today, _, _, unsaid := booksAgree(ctx, p, unpaired, dateOf(c.ask.Today), paired); unsaid == nil {
		out.whole = append(out.whole, today)
	}
	then.Pin.Changes, then.Pin.Prefer = at.Pin.Changes, at.Pin.Prefer
	if lined, _, _, unsaid := booksAgree(ctx, p, then, dateOf(c.ask.Today), book); unsaid == nil {
		out.lined = append(out.lined, lined)
	}
	return out, &pin, nil
}

// pinAtBase is the project's pin as the merge base has it.
func (c *placedCheck) pinAtBase(ctx context.Context, names port.FileNames) (model.Pin, error) {
	file := path.Join(c.l.Folder, projectPinPath)
	data, why, _, linked := fileAtBase(ctx, c.l, file, c.ask)
	if why != "" || linked != "" || data == nil {
		return model.Pin{}, fmt.Errorf("%w: the merge base's %s could not be read", ErrNotReady, file)
	}
	pin, err := project.ParsePin(names, file, data)
	if err != nil {
		return model.Pin{}, fmt.Errorf("%w: the merge base's %s: %w", ErrNotReady, file, err)
	}
	return pin, nil
}

// atBase is the project with the entries the merge base's lock was holds, each
// at its version there: where the pin lists a rulebook no more, the pin at the
// merge base says where it is from.
func (c *placedCheck) atBase(ctx context.Context, names port.FileNames, was model.LockRecord) (project.Loaded, error) {
	entries := c.l.Pin.Entries()
	if slices.ContainsFunc(was.Rulebooks, func(b model.LockRulebook) bool {
		return !slices.ContainsFunc(entries, func(e model.PinEntry) bool { return e.Rulebook == b.Release })
	}) {
		pin, err := c.pinAtBase(ctx, names)
		if err != nil {
			return project.Loaded{}, err
		}
		entries = pin.Entries()
	}
	var held []model.PinEntry
	for _, b := range was.Rulebooks {
		i := slices.IndexFunc(entries, func(e model.PinEntry) bool { return e.Rulebook == b.Release })
		if i < 0 {
			return project.Loaded{}, fmt.Errorf("%w: no pin lists the rulebook %s of the merge base's lock", ErrNotReady, b.Release)
		}
		e := entries[i]
		e.Version = b.Version
		held = append(held, e)
	}
	at := c.l.Of(0)
	first := held[0]
	at.Pin.Rulebook, at.Pin.Source, at.Pin.Version = first.Rulebook, first.Source, first.Version
	at.Pin.Places, at.Pin.Publishers, at.Pin.Take, at.Pin.More = first.Places, first.Publishers, first.Take, held[1:]
	at.Records.Lock = &was
	if len(held) > 1 {
		at.Copies = nil
	}
	return at, nil
}

// waitsOver holds each row of now to the row the merge base has at its entry,
// or else to befores, the settings of the base's release as each pin reads it: a
// row that fits one of them stands. A raise and then an upgrade writes what one
// has over a row of the base.
func waitsOver(file string, base map[project.WaitEntry]model.LockWait, befores []readSettings, now []model.LockWait) (out []model.GateFinding) {
	inForce := map[model.RuleID]bool{}
	for _, w := range base {
		inForce[w.Rule] = inForce[w.Rule] || w.Held != nil
	}
	// a raise leaves no row of a rule that holds nothing
	unheld := map[model.RuleID]bool{}
	for _, w := range now {
		unheld[w.Rule] = unheld[w.Rule] || w.Held == nil
	}
	refused := func(w model.LockWait, before map[project.WaitEntry]model.LockSetting) string {
		return waitRefused(w, base, before, inForce, unheld)
	}
	for _, w := range now {
		says := slices.DeleteFunc(slices.Clone(befores), func(b readSettings) bool { return b.out[w.Rule] })
		if len(says) == 0 {
			says = befores
		}
		why := refused(w, says[0].set)
		if why != "" && !slices.ContainsFunc(says[1:], func(b readSettings) bool { return refused(w, b.set) == "" }) {
			out = append(out, waitFinding(file, w, why))
		}
	}
	return out
}

// waitRefused is why the row w does not fit before, "" where it does. base are
// the merge base's rows, inForce the rules one of them holds a setting of, and
// unheld the rules with a row of now that holds nothing.
func waitRefused(w model.LockWait, base map[project.WaitEntry]model.LockWait, before map[project.WaitEntry]model.LockSetting, inForce, unheld map[model.RuleID]bool) string {
	e := waitEntryOf(w)
	if old, had := base[e]; had {
		set, in := before[e]
		switch {
		case in && !sameHeld(old.Held, w.Held) && sameHeld(&set, w.Held):
		case !sameHeld(old.Held, w.Held):
			return "and holds another value in force than the lock at the merge base"
		case w.Since > old.Since:
			return "since a later day than the lock at the merge base has it"
		}
		return ""
	}
	var want *model.LockSetting
	if set, had := before[e]; had {
		want = &set
	} else if ruleSetIn(before, w.Rule) && (!project.AsNew(inForce, w.Rule) || !unheld[w.Rule]) {
		want = &model.LockSetting{Severity: model.SeverityOff}
	}
	if !sameHeld(want, w.Held) {
		return "and holds another value in force than the release of the merge base has"
	}
	return ""
}

// ruleSetIn is whether before has a setting of rule.
func ruleSetIn(before map[project.WaitEntry]model.LockSetting, rule model.RuleID) bool {
	for e := range before {
		if e.Rule == rule {
			return true
		}
	}
	return false
}

func sameHeld(a, b *model.LockSetting) bool {
	if a == nil || b == nil {
		return a == b
	}
	return project.SameSetting(*a, *b) && slices.EqualFunc(a.Filled, b.Filled, func(x, y model.LockFill) bool {
		return x.Rule == y.Rule && project.SameValue(x.Options, y.Options) && project.SameValue(x.Fills, y.Fills)
	})
}
