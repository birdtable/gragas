package coreapi

import (
	"context"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// CheckProjectAt finds the project the working folder start is in, with the
// pin at pinFile, and checks it (project.Load, then CheckProject) at the
// release its lock names (project.AtLock, S14): until an upgrade's yes, a pin
// bumped past the lock changes nothing the check judges. A project that is not
// there to load (no repository, a source not there), a pin that is refused, a
// pin newer than this gragas reads, a lock's release the cache does not hold,
// and a cached copy the lock's digest does not hold, at the lock's release or
// at the pin's own where the lock holds it (heldAtPin), are each ErrNotReady,
// in the project's own words: the caller ends the run on not ready. The one
// exception is a release that is on this machine in no form, in a run that does
// not need it (uncheckedFor).
// Every read of the release goes through checkReaders. Each finding of a kind
// the ask names ends the check, on every way out with an answer (failOn).
func CheckProjectAt(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.ProjectCheck, error) {
	out, err := checkProjectAt(ctx, p, start, pinFile, ask)
	failOn(out.Findings, ask.FailOn)
	return out, err
}

// failOn marks each finding of one of kinds as one that ends the check, but for
// a weaker line the project's record holds: what is recorded stays cleared.
func failOn(findings []model.GateFinding, kinds []model.GateKind) {
	for i := range findings {
		if !findings[i].Recorded && slices.Contains(kinds, findings[i].Kind) {
			findings[i].Asked = true
		}
	}
}

// checkProjectAt is CheckProjectAt's answer, before the kinds the ask names.
func checkProjectAt(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.ProjectCheck, error) {
	rd := checkReaders(ctx, p, start, pinFile, ask)
	p, ask = openedThrough(p, ask, rd)
	l, err := loadTried(p, ask, start, pinFile)
	if err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if ask.Unreleased != "" {
		ask = writingNothing(ask)
	}
	if l.Records, err = projectRecords(p, ask.NamesFile, l, ask.Files); err != nil {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	if ask.Unreleased != "" {
		// what compares with the release is not asked, and the lock's record
		// is what each of those looks starts from. The plugins are held to
		// the lock all the same: they are read from the pin, not from here
		l.Records.Lock = nil
	}
	pinned := l
	if l, err = atLock(ctx, p, rd, ask.NamesFile, l, l.Records.Lock); err != nil {
		return uncheckedFor(p, pinned, ask, err)
	}
	for i := range l.Pin.Entries() {
		if err := heldAtPin(p.Tree, l.Of(i)); err != nil {
			return model.ProjectCheck{}, projectNotReady(maskedRefusal(p.Owned, ask.NamesFile, err))
		}
	}
	ask.start, ask.pinFile = start, pinFile
	// taken before anything is judged
	ask.read = newHeldInputs(p, l, ask.Files)
	if store, ok := ask.Answers.(*keptAnswers); ok {
		store.bind(p, ask.Kept, l.Root, ask.Plugins.Reads)
		defer store.trim()
	}
	out, got, err := checkProject(ctx, p, l, ask)
	if err != nil {
		return out, err
	}
	for _, w := range movedTagWarnings(l, got) {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: w})
	}
	if row := keepHolds(ctx, p, l, ask, out.Holds); row != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: row})
	}
	if ask.Unreleased != "" {
		names, _, err := readBookNames(p.Owned, ask.NamesFile)
		if err != nil {
			return model.ProjectCheck{}, err
		}
		out.Unreleased = triedRun(p, ask.NamesFile, ask.Unreleased, projectAt{start: start, pinFile: pinFile}, names)
	}
	return out, nil
}

// dateOf is the day today names, "" with no clock.
func dateOf(today func() string) string {
	if today == nil {
		return ""
	}
	return today()
}
