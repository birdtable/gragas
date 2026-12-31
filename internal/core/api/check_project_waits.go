package coreapi

// What check holds the lock's rows of the rules that wait to (spec S39, S40).
// A row holds a value back, so a row written by hand would switch a must rule
// off or weaker with nothing else to show it.

import (
	"context"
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

// renamedSince is what each id of old, the rules of from, is followed to in
// is, today's, whose rulebooks are came.
func renamedSince(from pinnedRelease, today *pinnedRelease, came []model.RulebookIdentity, old, is []model.Rule) map[model.RuleID][]model.RuleID {
	return project.IDsAfter(old, is, sameAsWritten(from, today, came))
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
	books, basePin, err := c.settledAtBase(ctx, p.FileNames, at, from.book())
	if err != nil {
		unchecked(err.Error())
		return
	}
	base := books.whole[0]
	from.built = &base
	old, is := ofBook(from.book().Rules, was.First().Release), ofBook(c.in.book.Rules, now.First().Release)
	came := []model.RulebookIdentity{c.in.book.Identity}
	if c.read != nil {
		came = releaseIdentities(*c.read)
	}
	renamed := renamedSince(from, c.read, came, old, is)
	pinned := c.l.Pin.Places
	if _, unfit := newPlaceFill(base, pinned); unfit != nil {
		pinned = nil
	}
	read := settingsRead{plugins: c.ask.Plugins.Plugins, root: c.ask.Plugins.Root, tools: c.from.tools(), targets: c.from.targets,
		renamed: renamed}
	left := unfollowedIDs(is, followedOld(is, pinLeftOut(c.in.book, c.l.Folder, project.TakeOf(c.l.Pin, c.in.book.Rules), c.l.Pin.Skips, dateOf(c.ask.Today)), c.units))
	take := project.TakeBefore(c.l.Pin, from.book().Rules, c.in.book.Rules, renamed)
	read.leftOut = c.baseLeftOut(from.book(), take, renamed, is, func(id model.RuleID) bool {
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
// so it leaves none out that stands under another id and is followed there. A
// line whose id no rule of is has, as where a base went back, still leaves out
// what it did. One with a subject goes by the tags of the release it is laid
// over.
func (c *placedCheck) baseLeftOut(book model.Book, take []model.Take, renamed map[model.RuleID][]model.RuleID, is []model.Rule, followed func(model.RuleID) bool) []plugin.RuleLeftOut {
	moved := func(rule string) bool {
		ids := idsOf(renamed, model.RuleID(rule))
		named := slices.ContainsFunc(is, func(r model.Rule) bool {
			return r.ID == model.RuleID(rule) || slices.Contains(r.Aliases, model.RuleID(rule))
		})
		if !named {
			return false
		}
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
