package coreapi

// gragas raise (spec S39, S40): the value that waits of one rule is taken into
// force, stricter or looser, and the project's files are built again with it.

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Raise is the change that takes what waits of rule, named by its id or an
// alias, out of the lock and places the files of the lock's release as that
// makes them. A rule of which nothing waits is refused, but for a project with an
// open run, which is not ready: what waited may be what a killed run took.
func Raise(ctx context.Context, p port.Ports, ask model.ChangeAsk, at LedgerAsk, rule string) (*Change, *model.Refusal, error) {
	return projectPlacing(ctx, p, ask, PlacesAsk{Start: at.Start, PinFile: at.PinFile, Project: at.Project, raise: rule})
}

// errNothingWaits is the cause of the refusal of a raise of a rule of which
// nothing waits.
var errNothingWaits = errors.New("nothing of the rule waits to be raised")

// raise takes the rows of rule out of the lock, and answers them; none for no
// rule.
func raise(lock *model.LockRecord, book model.Book, rule string) ([]model.LockWait, error) {
	if rule == "" {
		return nil, nil
	}
	id := model.RuleID(rule)
	var before []model.RuleID
	for _, r := range book.Rules {
		if r.ID == id || slices.Contains(r.Aliases, id) {
			id, before = r.ID, r.Aliases
		}
	}
	var out, rest []model.LockWait
	for _, w := range lock.Waits {
		if w.Rule == id || slices.Contains(before, w.Rule) {
			out = append(out, w)
		} else {
			rest = append(rest, w)
		}
	}
	if len(out) == 0 {
		// a stop with a cause is a refusal, not an error
		return nil, &model.PresetStop{Word: model.Refused, Why: "nothing of rule " + rule + " waits to be raised", Next: "gragas status", Cause: errNothingWaits}
	}
	lock.Waits, out = takenIn(out, rest)
	return out, nil
}

// nothingToRaise is raise's refusal of rule where no row of the lock waits
// for it, asked of a copy: raise takes rows out of the record it is given.
func nothingToRaise(lock *model.LockRecord, book model.Book, rule string) error {
	asked := *lock
	_, err := raise(&asked, book, rule)
	return err
}

// raiseWaits raises today's waits as asked, and takes the raised rows out of
// the lock.
func (out *projectPlaces) raiseWaits(lock, today *model.LockRecord, book model.Book, rule string) error {
	var err error
	if out.raised, err = raise(today, book, rule); err != nil || len(out.raised) == 0 {
		return err
	}
	lock.Waits = slices.DeleteFunc(slices.Clone(lock.Waits), func(w model.LockWait) bool {
		return slices.ContainsFunc(out.raised, func(r model.LockWait) bool { return r.Rule == w.Rule && waitEntryOf(r) == waitEntryOf(w) })
	})
	return nil
}

// takenIn is rest without the rows that hold a value at an entry of a row of
// raised, and raised with those rows after it: an entry is built one way, so
// with one of its rules raised nothing holds the others' values there.
func takenIn(raised, rest []model.LockWait) (left, out []model.LockWait) {
	entries := map[project.WaitEntry]bool{}
	for _, w := range raised {
		entries[project.WaitEntry{Tool: w.Tool, Target: w.Target, Key: w.Key}] = true
	}
	out = raised
	for _, w := range rest {
		if entries[project.WaitEntry{Tool: w.Tool, Target: w.Target, Key: w.Key}] && w.Held != nil && w.Held.Severity != model.SeverityOff {
			out = append(out, w)
		} else {
			left = append(left, w)
		}
	}
	return left, out
}

// lockHolds is what the plan says the lock is written for.
func lockHolds(raised []model.LockWait) string {
	if len(raised) > 0 {
		return "no longer holds the rule as waiting, and the digest of each file placed"
	}
	return "the digest of each file placed"
}

// raisedSections are the rows raise takes, as its plan says them: the named
// rule's first, then those of a rule that shares an entry with it.
func raisedSections(raised []model.LockWait, say func(string) string) []model.Section {
	if len(raised) == 0 {
		return nil
	}
	out := model.Section{Title: "Raised"}
	for _, w := range raised {
		line := project.RaisedLine(w)
		if w.Rule != raised[0].Rule {
			line += "; it shares that entry with " + string(raised[0].Rule) + ", so this raise takes it in too"
		}
		out.Lines = append(out.Lines, say(line))
	}
	return []model.Section{out}
}
