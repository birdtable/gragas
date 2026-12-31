package coreapi

// What check holds the lock's rows of the rules that wait to (spec S39, S40).
// A row holds a value back, so a row written by hand would switch a must rule
// off or weaker with nothing else to show it.

import (
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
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
// gragas.
func waitsAtBase(file string, was, now []model.LockWait) (out []model.GateFinding) {
	base := rowsByEntry(was)
	for _, w := range now {
		old, had := base[waitEntryOf(w)]
		switch {
		case had && (w.Looser != old.Looser || w.Changed != old.Changed):
			out = append(out, waitFinding(file, w, "and says otherwise than the lock at the merge base whether it is looser or changed"))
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
// does not have, or with another value waiting, is a finding and holds nothing
// back. A row new with the release is held to the merge base's (waitsSince).
func (c *placedCheck) waitsHeld(ctx context.Context, p port.Ports) {
	rec := c.l.Records.Lock
	if rec == nil || len(rec.Waits) == 0 {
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
	kept := make([]model.LockWait, 0, len(rec.Waits))
	for i, w := range refilled(rec.Waits, in.book, in.pinned) {
		set, built := now[waitEntryOf(w)]
		switch {
		case !binds(in.book, w):
			c.out.Findings = append(c.out.Findings, waitFinding(file, w, "and the release has no such entry of the rule"))
		case built && !project.SameSetting(set, w.Waiting):
			c.out.Findings = append(c.out.Findings, waitFinding(file, w, "for a value that is not the release's"))
		default:
			kept = append(kept, rec.Waits[i])
		}
	}
	lock := *rec
	lock.Waits = kept
	c.l.Records.Lock = &lock
	c.in.waits = refilled(kept, in.book, in.pinned)
	c.waitsSince(ctx, p, file)
}

// binds is whether the entry of the row w is one of its rule in book.
func binds(book model.Book, w model.LockWait) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool {
		return r.ID == w.Rule && slices.ContainsFunc(r.Bindings, func(b model.Binding) bool {
			return b.Tool == w.Tool && b.Target == w.Target && b.Key == w.Key
		})
	})
}

// waitsSince holds the rows of a lock that moved its release since the merge
// base: a row the base's lock has keeps what it holds, and any other holds
// what the base's release has at its entry, as upgrade writes it.
func (c *placedCheck) waitsSince(ctx context.Context, p port.Ports, file string) {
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
	if err != nil || was.Release == now.Release && was.ReleaseVersion() == now.ReleaseVersion() || was.ReleaseVersion() == "" {
		return
	}
	unchecked := func(why string) {
		c.unchecked("what the lock's rows of the rules that wait hold was not held to release " + was.ReleaseVersion() + " of the merge base: " + why)
	}
	at := c.l
	at.Pin.Version, at.Records.Lock = was.ReleaseVersion(), &was
	from, err := heldAtLock(ctx, p, at, c.ask)
	if err != nil {
		unchecked(err.Error())
		return
	}
	renamed := map[model.RuleID]model.RuleID{}
	for _, d := range release.Diff(rulesAlone(from.book.Rules), rulesAlone(c.in.book.Rules), nil).Rules {
		if d.Was != "" {
			renamed[d.Was] = d.ID
		}
	}
	pinned := c.l.Pin.Places
	if _, unfit := newPlaceFill(from.book, pinned); unfit != nil {
		pinned = nil
	}
	read := settingsRead{plugins: c.ask.Plugins.Plugins, root: c.ask.Plugins.Root, tools: c.from.tools(), targets: c.from.targets,
		renamed: renamed, leftOut: pinLeftOut(from.book, c.l.Folder, c.l.Pin.Take, c.l.Pin.Skips, dateOf(c.ask.Today))}
	before, err := read.of(ctx, projectBooked{book: from.book, pinned: pinned, units: c.units})
	if err != nil {
		unchecked(err.Error())
		return
	}
	c.out.Findings = append(c.out.Findings, waitsOver(file, rowsByEntry(renamedRows(refilled(was.Waits, c.in.book, c.in.pinned), renamed)), before, c.in.waits)...)
}

// waitsOver holds each row of now to the row the merge base has at its entry,
// or else to before, the settings of the base's release. A raise and then an
// upgrade writes what before has over a row of the base.
func waitsOver(file string, base map[project.WaitEntry]model.LockWait, before map[project.WaitEntry]model.LockSetting, now []model.LockWait) (out []model.GateFinding) {
	bound := map[model.RuleID]bool{}
	for e := range before {
		bound[e.Rule] = true
	}
	for _, w := range now {
		e := waitEntryOf(w)
		if old, had := base[e]; had {
			set, in := before[e]
			switch {
			case in && !sameHeld(old.Held, w.Held) && sameHeld(&set, w.Held):
			case !sameHeld(old.Held, w.Held):
				out = append(out, waitFinding(file, w, "and holds another value in force than the lock at the merge base"))
			case w.Since > old.Since:
				out = append(out, waitFinding(file, w, "since a later day than the lock at the merge base has it"))
			}
			continue
		}
		var want *model.LockSetting
		if set, had := before[e]; had {
			want = &set
		} else if bound[w.Rule] {
			want = &model.LockSetting{Severity: model.SeverityOff}
		}
		if !sameHeld(want, w.Held) {
			out = append(out, waitFinding(file, w, "and holds another value in force than the release of the merge base has"))
		}
	}
	return out
}

func sameHeld(a, b *model.LockSetting) bool {
	if a == nil || b == nil {
		return a == b
	}
	return project.SameSetting(*a, *b) && slices.EqualFunc(a.Filled, b.Filled, func(x, y model.LockFill) bool {
		return x.Rule == y.Rule && project.SameValue(x.Options, y.Options) && project.SameValue(x.Fills, y.Fills)
	})
}
