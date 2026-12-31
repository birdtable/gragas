package coreapi

// The upgrade of a pin whose list of rulebooks changed (spec S39, S40): one
// entry added, or one taken out. No release moves: each rulebook that stays is
// read at its lock, the one that came at the pin's version, and the one that
// went at its row of the lock. The files are made from the releases joined, as
// an upgrade of one rulebook of several makes them.

import (
	"context"
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// listReading is what readMove had read when it found the list changed.
type listReading struct {
	l        project.Loaded
	rec      project.Records
	lockFile string
	move     project.ListMove
	said     sayer
	say      func(string) string
	// unread says the release of the rulebook that went could not be read.
	unread bool
}

// refused stops the move of a list that says more than one thing.
func (in listReading) refused(ua UpgradeAsk) error {
	l, m := in.l, in.move
	switch {
	case len(m.Came)+len(m.Gone) > 1:
		return refusedUpgrade(advise("add or take out one rulebook at a time"), "%s and %s differ by more than one rulebook", l.PinPath, in.lockFile)
	case len(m.Gone) > 0 && ua.ContentHash != "":
		return refusedUpgrade(advise("run gragas upgrade with no --content-hash"), "the content hash is of a release that comes, and %s takes a rulebook out", l.PinPath)
	case ua.Rulebook != "" || ua.Version != "":
		return refusedUpgrade(advise("run gragas upgrade with no version and no "+rulebookFlag), "%s lists other rulebooks than %s holds, and that move takes no release of another", l.PinPath, in.lockFile)
	}
	for _, e := range l.Pin.Entries() {
		for _, r := range in.rec.Lock.Rulebooks {
			if r.Release == e.Rulebook && r.Version != e.Version {
				return refusedUpgrade(advise("set "+e.Rulebook+" back to release "+r.Version+" and move it once the list is locked"),
					"%s names release %s of %s, and %s holds %s", l.PinPath, e.Version, e.Rulebook, in.lockFile, r.Version)
			}
		}
	}
	return nil
}

// gone is the lock's row of the rulebook taken out, empty where none is.
func (in listReading) gone() model.LockRulebook {
	if len(in.move.Gone) == 0 {
		return model.LockRulebook{}
	}
	return in.move.Gone[0]
}

// lockedRelease is the release row of the lock names, read from source and
// held to the row.
func (r upgradeRead) lockedRelease(ctx context.Context, row model.LockRulebook, source string) (pinnedRelease, error) {
	v := r.l
	v.Pin.Rulebook, v.Pin.Source, v.Pin.Version, v.Pin.More = row.Release, source, row.Version, nil
	lock := *r.lock
	lock.Rulebooks = []model.LockRulebook{row}
	r.l, r.lock = v, &lock
	return r.locked(ctx)
}

// cameRelease is the release the entry e, new to the pin, names, held to the
// content hash hash where one is given. One its source withdraws is refused, as
// an upgrade refuses it.
func (r upgradeRead) cameRelease(ctx context.Context, e model.PinEntry, hash string) (pinnedRelease, error) {
	r.l.Pin.Rulebook, r.l.Pin.Source, r.l.Pin.Version, r.l.Pin.More = e.Rulebook, e.Source, e.Version, nil
	r.lock, r.givenHash = &model.LockRecord{}, hash
	src, err := r.source(ctx)
	if err != nil {
		return pinnedRelease{}, err
	}
	if w, out := release.Listed(src.list, e.Version); out {
		return pinnedRelease{}, refusedUpgrade(advise("name another release of "+r.said.say(e.Rulebook)+" in "+r.l.PinPath),
			"%s", withdrawnTarget(e.Version, w.Date, "which "+r.l.PinPath+" names", r.said.say(w.Reason)))
	}
	return r.target(ctx, upgradeTarget{version: e.Version}, nil)
}

// cameRow is the lock's row of got, a release the lock does not hold yet.
func cameRow(e model.PinEntry, got pinnedRelease) model.LockRulebook {
	row := model.LockRulebook{Release: e.Rulebook, Version: e.Version, Commit: got.held.Commit, Fingerprint: got.held.Hash, Files: []model.LockFile{}, Plugins: []model.LockPlugin{}}
	for _, f := range got.held.List.Files {
		row.Files = append(row.Files, model.LockFile{Path: f.Path, Digest: digest.Prefix + f.Digest})
	}
	return row
}

// joinedList is releases joined under names, or the one release there is.
func joinedList(r upgradeRead, names []string, releases []pinnedRelease) (pinnedRelease, error) {
	if len(releases) == 1 {
		return releases[0], nil
	}
	out, err := joinedRelease(r.p.Tree, names, releases)
	if err != nil {
		return pinnedRelease{}, notReadyUpgrade(advise("list rulebooks that agree, at releases that do"), "%s", r.said.say(err.Error()))
	}
	out.pin, out.source = releases[0].pin, releases[0].source
	return out, nil
}

// oldReleases are the releases of the lock's rows that were read: by name, and
// in the lock's order.
type oldReleases struct {
	held     map[string]pinnedRelease
	names    []string
	releases []pinnedRelease
}

// oldList reads the release of each row of the lock. The one of a rulebook
// taken out that cannot be read is left out, and in says so.
func (r upgradeRead) oldList(ctx context.Context, in *listReading) (oldReleases, error) {
	entries := r.l.Pin.Entries()
	old := oldReleases{held: map[string]pinnedRelease{}}
	for _, row := range in.rec.Lock.Rulebooks {
		source := row.Source
		i := slices.IndexFunc(entries, func(e model.PinEntry) bool { return e.Rulebook == row.Release })
		gone := i < 0
		if !gone {
			// an entry that stays is read where the pin says, never where the lock does
			source = entries[i].Source
		} else if !project.FetchedFrom(r.p.FileNames, source) {
			in.unread = true
			continue
		}
		got, err := r.lockedRelease(ctx, row, source)
		if ctx.Err() != nil {
			return old, ctx.Err()
		}
		if err != nil {
			if !gone {
				return old, err
			}
			// the cache and the source were asked, and neither gives the release
			// the row's fingerprint names: it goes all the same, and the plan says so
			in.unread = true
			continue
		}
		old.held[row.Release] = got
		old.names, old.releases = append(old.names, row.Release), append(old.releases, got)
	}
	return old, nil
}

// newList is the lock of the pin's list, in its order, with the release of
// each entry: was's for one that stays, the pin's version for one that came.
func (r upgradeRead) newList(ctx context.Context, in listReading, was map[string]pinnedRelease, hash string) (model.LockRecord, []string, []pinnedRelease, error) {
	lock := *in.rec.Lock
	lock.Rulebooks = nil
	var names []string
	var tos []pinnedRelease
	for _, e := range r.l.Pin.Entries() {
		got, held := was[e.Rulebook]
		i := slices.IndexFunc(in.rec.Lock.Rulebooks, func(row model.LockRulebook) bool { return row.Release == e.Rulebook })
		if held {
			lock.Rulebooks = append(lock.Rulebooks, in.rec.Lock.Rulebooks[i])
		} else {
			var err error
			if got, err = r.cameRelease(ctx, e, hash); err != nil {
				return lock, nil, nil, err
			}
			lock.Rulebooks = append(lock.Rulebooks, cameRow(e, got))
		}
		names, tos = append(names, e.Rulebook), append(tos, got)
	}
	return lock, names, tos, nil
}

// readListMove reads what the upgrade of a changed list plans from, and makes
// the files its yes writes, by who.
func readListMove(ctx context.Context, p port.Ports, who string, ua UpgradeAsk, in listReading) (upgrading, error) {
	if err := in.refused(ua); err != nil {
		return upgrading{}, err
	}
	l := in.l
	l.Records = in.rec
	entries := l.Pin.Entries()
	// the entry the files are written for: the one that came, else the first
	at := 0
	if len(in.move.Came) > 0 {
		at = in.move.Came[0]
	}
	r := upgradeRead{p: p, l: l, lock: in.rec.Lock, lockFile: in.lockFile, ask: ua.Project, publishers: ua.Publishers,
		packages: ua.packages, keep: ua.keep, said: in.said, say: in.say, line: ua.Line, stamp: ua.Build, checksums: ua.Checksums, at: at}
	w := upgradeWrite{r: r, listed: true, by: model.Stamp{By: who, On: p.Clock.Now().UTC().Format(time.DateOnly)}}
	if err := w.read(); err != nil {
		return upgrading{}, err
	}

	old, err := r.oldList(ctx, &in)
	if err != nil {
		return upgrading{}, err
	}
	was, oldNames, froms := old.held, old.names, old.releases
	lock, names, tos, err := r.newList(ctx, in, was, ua.ContentHash)
	if err != nil {
		return upgrading{}, err
	}
	switch gone := in.gone(); {
	case in.unread && ua.Unread != gone.Release:
		return upgrading{}, refusedUpgrade(advise("to take it out all the same, run gragas upgrade --unread "+in.say(gone.Release)),
			"release %s of %s could not be read: its rules, locked ones among them, are not named", in.say(gone.Version), in.say(gone.Release))
	case !in.unread && ua.Unread != "":
		return upgrading{}, refusedUpgrade(advise("run gragas upgrade with no --unread"), "no rulebook taken out of %s is unread", l.PinPath)
	}
	from, err := joinedList(r, oldNames, froms)
	if err != nil {
		return upgrading{}, err
	}
	to, err := joinedList(r, names, tos)
	if err != nil {
		return upgrading{}, err
	}
	from, to = from.paired(l.Pin.Same), to.paired(l.Pin.Same)
	if lock.Waits, err = in.waitsAfter(lock.Waits, from.book().Rules, oldNames[0]); err != nil {
		return upgrading{}, err
	}

	whole := l
	whole.Records.Lock = &lock
	view := whole.Of(at)
	if len(entries) > 1 {
		w.r.several = &severalMove{whole: whole, at: at, tos: tos}
	}
	w.r.l, w.r.lock = view, view.Records.Lock
	// a release read alone names its rules by no rulebook: these are whose
	w.sole = [2]string{oldNames[0], names[0]}
	got, err := w.r.listGot(ctx, listReleases{from: from, to: to, was: was[entries[at].Rulebook], one: tos[at]}, in)
	if err != nil {
		return upgrading{}, err
	}
	if err := w.judged(ctx, ua.values, got); err != nil {
		return upgrading{}, err
	}
	w.yes = got.code.answer.Publishers
	w.r.l = whole
	if err := w.listLines(ctx, got, in); err != nil {
		return upgrading{}, err
	}
	if err := w.placedOn(ctx, got); err != nil {
		return upgrading{}, err
	}
	if err := w.harnesses(ctx, got.to); err != nil {
		return upgrading{}, err
	}
	if err := w.listNamed(ctx, got, in); err != nil {
		return upgrading{}, err
	}
	u, err := w.files(ctx, got)
	if err != nil {
		return upgrading{}, err
	}
	u.listed, u.open = true, w.openRows
	u.came = in.cameHash(got)
	if u.moved, err = w.movedLines(ctx, got, u.ci); err != nil {
		return upgrading{}, err
	}
	u.places = waitSections(w.held, in.say)
	return u, nil
}
