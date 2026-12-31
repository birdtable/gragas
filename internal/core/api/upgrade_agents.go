package coreapi

// An upgrade brings the files of every harness the project is opted in to up to
// the target's rules (S17).

import (
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// lockedIn are the names of the harness plugins lock is opted in to: those of
// its list of written files.
func lockedIn(lock model.LockRecord) []string {
	var names []string
	for _, w := range lock.Written {
		names = append(names, w.Plugin)
	}
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

// harnesses plans the files of every harness the lock is opted in to from the
// release to, through the plugins that release ships, which place read. One it
// does not ship, or that is not approved, ends the upgrade before it writes, as a
// tool's plugin does. A project opted in to none opens no plugin. Over a pin of
// several rulebooks, to is the releases of all of them joined, and the lock is
// the whole one, whose first row lists every harness that wrote a file.
func (w *upgradeWrite) harnesses(ctx context.Context, to pinnedRelease) error {
	r, l := w.r, w.r.l
	lock, pin := *r.lock, l.Pin
	var left *model.Pin // the pin the move leaves, of several rulebooks
	if s := r.several; s != nil {
		lock = *s.whole.Records.Lock
		moved := r.moved()
		moved.Version = to.pin.version
		pin = pinWith(pin, r.at, moved)
		l.Pin, left = pin, &pin
	}
	if left == nil && len(pin.Same) > 0 {
		left = &pin // a switch writes pairs that the pin on disk has not yet
	}
	names := lockedIn(lock)
	if len(names) == 0 {
		return nil
	}
	if agentsHeld(l, to.book()) {
		// no file is planned, so the lock keeps the list of those written before
		w.kept = append(w.kept, r.say(heldAgents(l, r.lock.WrittenFiles())))
		return nil
	}
	start := path.Join(string(l.Root), l.Folder)
	root, err := r.p.Tree.Open(start)
	if err != nil {
		return projectNotReady(err)
	}
	from := harnessesFrom{bundles: shippedBundles(w.shipped), line: r.ask.Line, to: &w.brings.to}
	o := openHarnesses(ctx, r.p.Trust, from, root, names)
	if o.refused != nil {
		return o.refused
	}
	tables, _, err := bookOfRelease(r.p, to, to.book(), pin, r.ask.Releases.Contracts)
	if err != nil {
		return err
	}
	// the lines of change are judged as check judges them
	kept := l.WithPackages(w.packages)
	kept.Pin.Changes = slices.Concat(l.Pin.Changes, r.keep.changed)
	changed, err := agentChanged(ctx, r.p.Owned, r.ask.NamesFile, kept, to.book(), dateOf(r.ask.Today))
	if err != nil {
		return err
	}
	pairs, err := changed.withOwnPairs(ctx, ownOf{r.p, kept, r.ask.OpenHistory}, releaseExamples(to), to.book(), dateOf(r.ask.Today), releasePairs(r.p, to))
	if err != nil {
		return err
	}
	if w.agents, err = agentsFrom(ctx, r.p, agentSource{said: changed, root: root, start: start, pin: left, open: o.open, lock: lock, tables: tables, joined: joinedOf(to, to.book()), ask: r.ask, added: r.keep.added, skips: r.skips, pairs: pairs}); err != nil {
		return err
	}
	w.agentSections = agentsInPlan(o.open, w.agents.targets, w.agents, r.ask.Line, r.say)
	w.kept = keptLines(w.agents, r.ask.Line, r.say, names...)
	for i, t := range w.agents.targets {
		w.agents.targets[i].Path = path.Join(l.Folder, t.Path)
	}
	for i, in := range w.agents.inputs {
		w.agents.inputs[i].Path = path.Join(l.Folder, in.Path)
	}
	for _, h := range o.open {
		w.folders = append(w.folders, path.Join(l.Folder, h.spec.Folder, "*"))
	}
	return nil
}

// upgraded is the provenance of the lock moved to in's release: this upgrade,
// or, where the release stays, that of the move that made the lock. A lock that
// names no rulebook is of the one the pin names; one of another rulebook was
// moved by no upgrade, and the lock then says nothing of it.
func (w upgradeWrite) upgraded(in project.UpgradeInput) *model.LockProvenance {
	from, to := model.LockRelease{Release: w.r.lock.First().Release, Version: w.r.lock.First().Version}, model.LockRelease{Release: in.Rulebook, Version: in.To}
	switch {
	case from == to:
		return w.r.lock.First().Provenance
	case from.Release == "":
		from.Release = to.Release
	}
	if from.Release != to.Release || from == to {
		return nil
	}
	return &model.LockProvenance{From: from, To: to, On: w.by.On}
}
