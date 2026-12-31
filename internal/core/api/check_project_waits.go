package coreapi

// What check holds the lock's rows of the rules that wait to (spec S39, S40).
// A row holds a value back, so a row written by hand would switch a must rule
// off or weaker with nothing else to show it.

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

const waitsFix = "take the row out of the lock, which takes what waits into force, or put the lock back as gragas upgrade wrote it"

// waitFinding is one row of the lock at file that check does not take.
func waitFinding(file string, w model.LockWait, msg string) model.GateFinding {
	return gateFinding(model.GateLockChanged, "rule "+string(w.Rule), file, 0,
		file+" has "+string(w.Rule)+" ("+w.Tool+" "+w.Key+") wait, "+msg, waitsFix)
}

func waitEntryOf(w model.LockWait) project.WaitEntry {
	return project.WaitEntry{Rule: w.Rule, Tool: w.Tool, Target: w.Target, Key: w.Key}
}

// rowsByEntry are waits by the entry each is of.
func rowsByEntry(waits []model.LockWait) map[project.WaitEntry]model.LockWait {
	out := map[project.WaitEntry]model.LockWait{}
	for _, w := range waits {
		out[waitEntryOf(w)] = w
	}
	return out
}

// waitsAtBase holds the rows of the lock at file to those of was, the merge
// base's lock of the same release: a row gone is a raise, and one that is new,
// holds another value back or counts from a later day was written by no run of
// gragas. added names the rulebooks, "" for the first, whose release the
// base's lock does not hold, so a new row of one is no run's either.
func waitsAtBase(file string, was, now []model.LockWait, added map[string]bool) (out []model.GateFinding) {
	base := rowsByEntry(was)
	for _, w := range now {
		old, had := base[waitEntryOf(w)]
		book, _, _ := w.Rule.Booked()
		switch {
		case had && (w.Looser != old.Looser || w.Changed != old.Changed):
			out = append(out, waitFinding(file, w, "and says otherwise than the lock at the merge base whether it is looser or changed"))
		case !had && added[book]:
			out = append(out, waitFinding(file, w, "and no run of gragas writes one for a rulebook added or moved since the merge base"))
		case !had:
			out = append(out, waitFinding(file, w, "and the lock at the merge base, of the same release, does not"))
		case !sameHeld(old.Held, w.Held):
			out = append(out, waitFinding(file, w, "and holds another value in force than the lock at the merge base"))
		case w.Since > old.Since:
			out = append(out, waitFinding(file, w, "since a later day than the lock at the merge base has it"))
		}
	}
	return out
}

// waitsHeld holds the rows to the release the lock holds: a row of an entry it
// does not have is a finding and holds nothing back, and so is, on one
// rulebook, a row with another value waiting. Of several, what a row waits for
// is worked out today, so what the lock says of it is no finding. A row new with
// the release is held to the merge base's (waitsSince).
func (c *placedCheck) waitsHeld(ctx context.Context, p port.Ports) {
	waits := c.l.Records.Lock.WaitRows()
	if len(waits) == 0 {
		return
	}
	file := path.Join(c.l.Folder, project.LockPath)
	in := c.in
	read := settingsRead{plugins: c.ask.Plugins.Plugins, root: c.ask.Plugins.Root, tools: c.from.tools(), targets: c.from.targets}
	// no row holds what an own rule says, as in upgrade
	released := in
	released.book.Rules = releaseRules(in.book.Rules)
	now, err := read.of(ctx, released)
	if err != nil {
		c.unchecked("whether the lock's rows of the rules that wait are the release's was not checked: " + err.Error())
		return
	}
	several := ofSeveral(released.book)
	kept := make([]model.LockWait, 0, len(waits))
	for i, w := range refilled(waits, in.book, in.pinned) {
		set, built := now[waitEntryOf(w)]
		switch {
		case !binds(in.book, w):
			c.out.Findings = append(c.out.Findings, waitFinding(file, w, "and the release has no such entry of the rule"))
		case !several && built && !project.SameSetting(set, w.Waiting):
			c.out.Findings = append(c.out.Findings, waitFinding(file, w, "for a value that is not the release's"))
		default:
			kept = append(kept, waits[i])
		}
	}
	lock := *c.l.Records.Lock
	lock.Waits = kept
	c.l.Records.Lock = &lock
	today, err := todaysWaits(ctx, c.ask.Plugins.Plugins, c.ask.Plugins.Root, released.book, refilled(kept, in.book, in.pinned), now)
	if err != nil {
		c.unchecked("what the lock's rows of the rules that wait bring in today was not asked: " + err.Error())
		today = refilled(kept, in.book, in.pinned)
	}
	c.in.waits = today
	if several {
		*c.said = today
	}
	c.waitsSince(ctx, p, file, now, func() map[project.WaitEntry]model.LockSetting {
		return ifNothingLeftOut(ctx, read, released, now)
	})
}

// ifNothingLeftOut is today with, for each entry that has no setting today, the
// one it would have if the pin left nothing out: the row of a rule the pin
// leaves out holds again once the line goes. An entry with no setting even so,
// or in a release that cannot be read like that, is still in none.
func ifNothingLeftOut(ctx context.Context, read settingsRead, released projectBooked, today map[project.WaitEntry]model.LockSetting) map[project.WaitEntry]model.LockSetting {
	// empty and not nil, so that the read puts no leftOut of its own there
	released.leftOut, released.units = []plugin.RuleLeftOut{}, nil
	all, err := read.of(ctx, released)
	if err != nil {
		return today
	}
	maps.Copy(all, today)
	return all
}

// binds is whether the entry of the row w is one of its rule in book.
func binds(book model.Book, w model.LockWait) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool {
		return r.ID == w.Rule && slices.ContainsFunc(r.Bindings, func(b model.Binding) bool {
			return b.Tool == w.Tool && b.Target == w.Target && b.Key == w.Key
		})
	})
}

// waitsSince holds the rows of a lock that moved a release since the merge
// base: a row the base's lock has keeps what it holds, and any other holds
// what the base's releases, joined, have at its entry, as upgrade and switch
// write it. unleft gives today's settings with nothing left out by the pin.
func (c *placedCheck) waitsSince(ctx context.Context, p port.Ports, file string, today map[project.WaitEntry]model.LockSetting, unleft func() map[project.WaitEntry]model.LockSetting) {
	now := c.l.Records.Lock
	if c.ask.BaseRef == "" || len(now.Waits) == 0 {
		return
	}
	data, why, _, linked := fileAtBase(ctx, c.l, file, c.ask)
	if why != "" || linked != "" {
		return // lockBaseChecks says why
	}
	if data == nil {
		c.unchecked("the lock's rows of the rules that wait were not held to the merge base: it has no " + file)
		return
	}
	was, err := project.ReadLockRecord(file, data)
	if err != nil || !lockMoved(was, *now) {
		return
	}
	// every row the lock holds is held to the base, also one in which nothing
	// waits today: a later move goes on from what it holds
	recorded := refilled(now.Waits, c.in.book, c.in.pinned)
	unchecked := func(why string) {
		// a rulebook that did not move needs no release to be held
		held := was
		held.Waits = refilled(was.Waits, c.in.book, c.in.pinned)
		c.out.Findings = append(c.out.Findings, unmovedAtBase(file, held, *now, recorded, unleft())...)
		c.unchecked("what the lock's rows of the rules that wait hold was not held to the releases of the merge base: " + why)
	}
	at, err := c.atBase(ctx, p.FileNames, was)
	if err != nil {
		unchecked(err.Error())
		return
	}
	from, err := heldAtLock(ctx, p, at, c.ask)
	if err != nil {
		unchecked(err.Error())
		return
	}
	books, basePin, err := c.settledAtBase(ctx, p.FileNames, at, from.book)
	if err != nil {
		unchecked(err.Error())
		return
	}
	from.book = books.whole[0]
	old, is := ofBook(from.book.Rules, was.First().Release), ofBook(c.in.book.Rules, now.First().Release)
	renamed := project.IDsAfter(old, is)
	pinned := c.l.Pin.Places
	if _, unfit := newPlaceFill(from.book, pinned); unfit != nil {
		pinned = nil
	}
	read := settingsRead{plugins: c.ask.Plugins.Plugins, root: c.ask.Plugins.Root, tools: c.from.tools(), targets: c.from.targets,
		renamed: renamed}
	left := unfollowedIDs(is, followedOld(is, pinLeftOut(c.in.book, c.l.Folder, project.TakeOf(c.l.Pin, c.in.book.Rules), c.l.Pin.Skips, dateOf(c.ask.Today)), c.units))
	take := project.TakeBefore(c.l.Pin, from.book.Rules, c.in.book.Rules, renamed)
	read.leftOut = c.baseLeftOut(from.book, take, renamed, func(id model.RuleID) bool {
		return !left[id] && slices.ContainsFunc(is, func(r model.Rule) bool { return r.ID == id })
	})
	then := underLines(c.declared, c.l.Folder, take)
	readings := []releaseReading{{book: books.whole[0], leftOut: read.leftOut, units: then}}
	if basePin != nil {
		units, out, _ := c.underPin(*basePin, books.whole[0], old)
		readings[0] = releaseReading{book: books.whole[0], leftOut: out, units: units}
		for _, today := range books.whole[1:] {
			readings = append(readings, releaseReading{book: today, leftOut: read.leftOut, units: then})
		}
	}
	before, err := read.ofEach(ctx, readings, old, pinned)
	if err != nil {
		unchecked(err.Error())
		return
	}
	baseRows := refilled(was.Waits, c.in.book, c.in.pinned)
	rows, leftRows := splitByFollowed(was, recorded, left)
	held := rowsByEntry(renamedRows(baseRows, renamed, old, followedOld(old, read.leftOut, then), arrivedRules(old, is)))
	c.out.Findings = append(c.out.Findings, waitsOver(file, held, before, rows)...)
	if len(leftRows) == 0 {
		return
	}
	found, err := c.leftRowsHeld(ctx, p, file, leftRowsOf{
		was: baseRows, rows: leftRows, from: books.lined, old: old, is: is,
		renamed: renamed, pinned: pinned, read: read,
	})
	c.out.Findings = append(c.out.Findings, found...)
	if err != nil {
		c.unchecked("what the lock's rows of the rules that wait hold, of those the pin leaves out, was not held to the merge base: " + err.Error())
	}
}

// splitByFollowed are the rows of recorded that are of a rulebook was has, apart:
// those of rules the pin follows and those of left, which it does not. A row of
// a rulebook the base does not have is lockBaseChecks' finding.
func splitByFollowed(was model.LockRecord, recorded []model.LockWait, left map[model.RuleID]bool) (rows, leftRows []model.LockWait) {
	for _, w := range recorded {
		switch {
		case !ofBase(was, w):
		case left[w.Rule]:
			leftRows = append(leftRows, w)
		default:
			rows = append(rows, w)
		}
	}
	return rows, leftRows
}

// baseLeftOut is what the pin's lines leave out of the merge base's release,
// whose take is take. A line of skip with a rule names it by the id it has now,
// so it leaves none out that stands under another id and is followed there. One
// with a subject goes by the tags of the release it is laid over.
func (c *placedCheck) baseLeftOut(book model.Book, take []model.Take, renamed map[model.RuleID][]model.RuleID, followed func(model.RuleID) bool) []plugin.RuleLeftOut {
	moved := func(rule string) bool {
		ids := idsOf(renamed, model.RuleID(rule))
		return !slices.Equal(ids, []model.RuleID{model.RuleID(rule)}) && slices.ContainsFunc(ids, followed)
	}
	skips := slices.DeleteFunc(project.SkipsByRuleID(c.l.Pin.Skips, book.Rules), func(k model.Skip) bool {
		return !project.OfSubject(k) && moved(k.Rule)
	})
	return pinLeftOut(book, c.l.Folder, take, skips, dateOf(c.ask.Today))
}

// leftRowsOf is what the rows of rules the pin does not follow now are held
// by.
type leftRowsOf struct {
	// was are the rows of the merge base's lock, rows those to hold.
	was, rows []model.LockWait
	// from is the merge base's release, settled as settledAtBase has it, old its
	// rules and is those of the lock's.
	from    []model.Book
	old, is []model.Rule
	renamed map[model.RuleID][]model.RuleID
	pinned  map[string]any
	read    settingsRead
}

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
	if today, _, _, unsaid := booksAgree(ctx, p, at, dateOf(c.ask.Today), book); unsaid == nil {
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
