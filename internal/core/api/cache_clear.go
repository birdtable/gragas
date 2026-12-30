package coreapi

// cache clear: the ended runs of a root's file journal that began longer ago
// than the keep age are forgotten with their copies, and every open run
// stays, whatever its age (an open run is evidence a roll-back needs). The scratch folders a stopped
// run left are removed with them: each folder holds a lock of its own while a
// run of any root uses it, and the Sandbox's sweep takes each without waiting
// and leaves a held one, which the clear names as in use, so a clear never
// waits on a run of another root and no run waits on a clear. The folders a
// grant's caches are kept in from one step to the next
// go with them, through the Steps, whatever their age: a cache is the tool's
// to fill again, and gragas keeps no record of when one was last used. No
// lock keeps a step off them: a step that runs while the clear sweeps may
// lose its cache and fail, and the next step makes the folders again. The
// plan reads alone, and counts the scratch folders through the Sandbox and
// the cache folders through the Steps, each by the rule its sweep removes
// by; the clear takes the root lock (store.consistency.1), and calls the
// file journal's Forget, the Sandbox's Sweep and the Steps'.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The types below live in the model, so the kit can name them.
type (
	// ClearPlan is what a clear would do, as the model holds it.
	ClearPlan = model.ClearPlan
	// Cleared is how a clear ended, as the model holds it.
	Cleared = model.Cleared
)

// CacheClearSchema is the schema number of ClearPlan and Cleared. A
// document's number moves only when its shape does, and the file journal
// left these two as they were.
const CacheClearSchema = 1

// CacheClearPlan counts, from the journal, the Sandbox and the Steps alone,
// what a clear would remove at keepSeconds: the scratch folders are the ones
// the Sandbox's Sweep would remove now, and the cache folders the ones the
// Steps' SweepCaches would. It writes nothing.
func CacheClearPlan(_ context.Context, ports port.Ports, root model.Root, keepSeconds int64) (ClearPlan, error) {
	runs, err := ports.FileJournal.Runs(root)
	if err != nil {
		return ClearPlan{}, fmt.Errorf("the journal could not be read: %w", err)
	}
	out := ClearPlan{Schema: CacheClearSchema, Runs: []string{}}
	old, keep, open := forgettable(runs, ports.Clock.Now().Unix(), keepSeconds)
	out.Runs = append(out.Runs, old...)
	out.Remove, out.Keep, out.Open = len(old), keep, open
	if out.Scratch, err = ports.Sandbox.Left(); err != nil {
		return ClearPlan{}, fmt.Errorf("the scratch folders could not be counted: %w", err)
	}
	if out.Tools, err = ports.Steps.CachesLeft(); err != nil {
		return ClearPlan{}, fmt.Errorf("the tools' cache folders could not be counted: %w", err)
	}
	return out, nil
}

// forgettable splits runs, newest first, as a clear sees them at now: the ids
// of the ended runs that began keepSeconds ago or longer, oldest first, how
// many ended runs it keeps, and how many runs are open, which it never
// touches.
func forgettable(runs []model.FileRun, now, keepSeconds int64) (old []string, keep, open int) {
	for _, r := range slices.Backward(runs) {
		switch {
		case r.Outcome == "":
			open++
		case r.Began <= now-keepSeconds:
			old = append(old, r.ID)
		default:
			keep++
		}
	}
	return old, keep, open
}

// forgetOld forgets the runs the plan names, and answers how many it did. A
// journal that cannot be read whole forgets none; a run it cannot forget ends
// the sweep there. A clear stopped inside a removal may leave the bytes of a
// run the journal lists no more: a Forget removes them with its own run's, and
// where there is no run to forget, one of no run removes them. A journal that
// is held then, as a read holds it, leaves them to the next clear.
func forgetOld(ports port.Ports, root model.Root, keepSeconds int64) (int, error) {
	runs, err := ports.FileJournal.Runs(root)
	if err != nil {
		return 0, err
	}
	old, _, _ := forgettable(runs, ports.Clock.Now().Unix(), keepSeconds)
	if len(old) == 0 {
		if err := ports.FileJournal.Forget(root, ""); !errors.Is(err, port.ErrHeld) {
			return 0, err
		}
		return 0, nil
	}
	for n, id := range old {
		if err := ports.FileJournal.Forget(root, id); err != nil {
			return n, fmt.Errorf("run %s: %w", id, err)
		}
	}
	return len(old), nil
}

// CacheClear forgets the ended runs that began longer ago than keepSeconds in
// the file journal of root, removes every scratch folder no run of any root
// holds, and every folder a grant's caches are kept in, under the root lock.
// Another run holding the root lock is waited for as reads says, not at all
// where it is nil; still held, the clear ends busy and removes
// nothing; a scratch folder a run holds stays and is named in InUse, and the clear ends
// done. A sweep that fails after an earlier one removed something says how
// many runs and folders were removed. A folder named like a login is hidden
// in Observed and InUse.
func CacheClear(ctx context.Context, ports port.Ports, root model.Root, keepSeconds int64, reads *Reads) (Cleared, error) {
	hold, err := reads.take(ctx, ports.Lock, root)
	if errors.Is(err, port.ErrHeld) {
		return Cleared{Schema: CacheClearSchema, Word: model.Busy, Observed: sayNoLogin(err.Error())}, nil
	}
	if err != nil {
		return Cleared{}, fmt.Errorf("the lock could not be taken: %w", err)
	}
	n, serr := forgetOld(ports, root, keepSeconds)
	if serr != nil {
		serr = fmt.Errorf("the journal could not be swept: %w", serr)
	}
	var folders, tools int
	var inUse []string
	if serr == nil {
		if folders, inUse, serr = ports.Sandbox.Sweep(); serr != nil {
			serr = fmt.Errorf("%s and %s were removed, and then the scratch folders could not be swept: %w",
				model.Plural(n, "run"), model.Plural(folders, "scratch folder"), serr)
		}
	}
	if serr == nil {
		if tools, serr = ports.Steps.SweepCaches(); serr != nil {
			serr = fmt.Errorf("%s, %s and %s were removed, and then the tools' cache folders could not be swept: %w",
				model.Plural(n, "run"), model.Plural(folders, "scratch folder"), model.Plural(tools, "cache folder"), serr)
		}
	}
	if rerr := ports.Lock.Release(hold); rerr != nil {
		serr = errors.Join(serr, fmt.Errorf("the lock could not be put back: %w", rerr))
	}
	for i, dir := range inUse {
		inUse[i] = sayNoLogin(dir)
	}
	got := Cleared{Schema: CacheClearSchema, Word: model.Done, Removed: n, Scratch: folders, InUse: inUse, Tools: tools}
	if serr != nil {
		got.Word = model.Failed
		return got, serr
	}
	return got, nil
}
