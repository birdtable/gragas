package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// readMove reads what an upgrade plans from: the project's pin and records,
// the release its lock holds, what the source lists and withdraws, the
// installed builds, and the target those choose, held to every record of it;
// and it makes the files the yes writes, by who. The pin's and the records'
// digests are taken before the source is read, so a file changed during the
// fetch is one the plan does not hold.
func readMove(ctx context.Context, p port.Ports, who string, ua UpgradeAsk, said sayer, say func(string) string) (upgrading, error) {
	if err := ctx.Err(); err != nil {
		return upgrading{}, err
	}
	// neither a version nor a hash is ever an address: each is refused below
	ua.Version, ua.ContentHash = ShownWord(ua.Version), ShownWord(ua.ContentHash)
	pask := ua.Project
	if pask.Files.Lock == "" {
		return upgrading{}, errors.New("the command names no lock file")
	}
	l, err := loadPin(p, pask.NamesFile, ua.Start, ua.PinFile)
	if err != nil {
		return upgrading{}, projectNotReady(err)
	}
	rec, err := projectRecords(p, pask.NamesFile, l, pask.Files)
	if err != nil {
		return upgrading{}, projectNotReady(err)
	}
	lockFile := path.Join(l.Folder, pask.Files.Lock)
	if m, moved := project.ListMoved(l.Pin, rec.Lock); moved {
		return readListMove(ctx, p, who, ua, listReading{l: l, rec: rec, lockFile: lockFile, move: m, said: said, say: say})
	}
	if ua.Unread != "" {
		return upgrading{}, refusedUpgrade(advise("run gragas upgrade with no --unread"), "%s takes no rulebook out", l.PinPath)
	}
	at, err := movingEntry(l, ua.Rulebook, said)
	if err != nil {
		return upgrading{}, err
	}
	several, view, lock, err := movingView(l, rec, at, lockFile)
	if err != nil {
		return upgrading{}, err
	}
	if err := upgradable(view, lock, lockFile, ua.Version, said); err != nil {
		if errors.Is(err, errNoLock) {
			err = unlocked(ctx, p, pask.Releases, view, err)
		}
		return upgrading{}, err
	}
	r := upgradeRead{several: several, p: p, l: view, lock: lock, lockFile: lockFile, ask: pask, given: ua.Version, givenHash: ua.ContentHash, publishers: ua.Publishers, packages: ua.packages, keep: ua.keep, said: said, say: say, line: ua.Line}
	r.stamp, r.checksums = ua.Build, ua.Checksums
	w := upgradeWrite{r: r, by: model.Stamp{By: who, On: p.Clock.Now().UTC().Format(time.DateOnly)}}
	if err := w.read(); err != nil {
		return upgrading{}, err
	}
	got, err := r.input(ctx)
	if err != nil {
		return upgrading{}, err
	}
	if err := w.judged(ctx, ua.values, got); err != nil {
		return upgrading{}, err
	}
	// the lock will name the installed build of the release it takes
	w.installed, w.yes = got.place, got.code.answer.Publishers
	if err := w.linesStand(ctx, rec.Lock, view, at, got); err != nil {
		return upgrading{}, err
	}
	if err := w.placedOn(ctx, got); err != nil {
		return upgrading{}, err
	}
	if err := w.harnesses(ctx, got.to); err != nil {
		return upgrading{}, err
	}
	u, err := w.files(ctx, got)
	if err != nil {
		return upgrading{}, err
	}
	u.open = w.openRows
	if u.moved, err = w.movedLines(ctx, got, u.ci); err != nil {
		return upgrading{}, err
	}
	opened, err := openedSection(got.from.book(), got.to.book(), w.r.l.Pin, say)
	if err != nil {
		return upgrading{}, fmt.Errorf("upgrade: %w", err)
	}
	u.places = w.r.belowMoves(ctx, got.to, opened)
	u.places = append(u.places, waitSections(w.held, say)...)
	return u, nil
}

// movingView is, for a pin of several rulebooks, the move of the entry at, and
// the project and lock as that rulebook alone sees them. For a pin of one they
// are l and the lock of rec, with no move of several.
func movingView(l project.Loaded, rec project.Records, at int, lockFile string) (*severalMove, project.Loaded, *model.LockRecord, error) {
	if len(l.Pin.More) == 0 {
		return nil, l, rec.Lock, nil
	}
	several := &severalMove{whole: l, at: at}
	several.whole.Records = rec
	view := several.view()
	lock := view.Records.Lock
	if lock.NoRelease() {
		return nil, view, nil, refusedUpgrade(toType(statusLine), "%s holds no release of %s, which %s lists: a move needs every rulebook locked", lockFile, view.Pin.Rulebook, l.PinPath)
	}
	return several, view, lock, nil
}

// linesStand refuses a move after which a line of a pin would not stand as it
// does now: for a pin of several rulebooks as wholeAgain reads it, and for any
// pin a line of take.
func (w *upgradeWrite) linesStand(ctx context.Context, lock *model.LockRecord, view project.Loaded, at int, got upgradeGot) error {
	if w.r.several != nil {
		if err := w.wholeAgain(ctx, lock, view.Pin.Rulebook, got); err != nil {
			return err
		}
	}
	return takeStop(ctx, w.r, view, at, got)
}

// wholeAgain turns w from the view of the rulebook moved to the whole project,
// keeping the lines of change as they were judged, and refuses a move after
// which a line would name other rules.
func (w *upgradeWrite) wholeAgain(ctx context.Context, lock *model.LockRecord, moved string, got upgradeGot) error {
	several, changes := w.r.several, w.r.l.Pin.Changes
	if err := several.readPackages(ctx, w.r, got.to.book()); err != nil {
		return err
	}
	w.r.l, _ = several.project(lock, "", got.place)
	w.r.l.Pin.Changes, w.r.at = changes, several.at
	after := map[string]string{}
	got.in.Skips = w.r.l.Pin.Skips
	for _, m := range project.Rekeys(project.SkipMoves(got.in)) {
		after[m.Skip.Rule] = string(m.To)
	}
	for _, m := range w.moved {
		if m.To != "" {
			after[m.Line.Rule] = string(m.To)
		}
	}
	// the lines of the project's pin as it was written, before a followed one went
	stood := w.r.l
	stood.Pin.Changes = w.changesWere
	return reboundStop(w.r, moved, namingLines(stood, after), got.from, got.to, project.FollowUpgrade(moved, got.from.book().Rules, got.to.book().Rules, sameAcross(got.from, got.to)))
}
