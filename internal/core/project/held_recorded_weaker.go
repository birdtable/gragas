package project

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// WeakerRow is a row of the checks file that asks less of its recorded run than it did. Lost is each thing it no longer
// asks, in words that hold the project's own names, empty only where the command alone changed.
type WeakerRow struct {
	Rule, Command string
	// Now is the command the row has now, where that is told: one row of the rule was left over on each side.
	Now  string
	Lost []string
}

// WeakerRecorded is each row of was that asked for a recorded run and that no row of now asks as much for, in the order
// of was. A row is known by its rule and its command. One row of a rule left over on each side is the same row with
// another command, and is told so; any other row that no row of now matches is gone. What was raised or added is not
// weaker.
func WeakerRecorded(was, now []model.HeldCheck) []WeakerRow {
	var out []WeakerRow
	for _, w := range was {
		if w.Recorded == nil {
			continue
		}
		if n, ok := renamed(w, was, now); ok {
			out = append(out, WeakerRow{Rule: w.Rule, Command: w.Command, Now: n.Command, Lost: lostBetween(*w.Recorded, n.Recorded)})
			continue
		}
		if lost := lostOf(w, now); len(lost) != 0 {
			out = append(out, WeakerRow{Rule: w.Rule, Command: w.Command, Lost: lost})
		}
	}
	return out
}

// renamed is the row of now that took w's place under another command: w and it are the only rows of their rule that
// the other side has none for.
func renamed(w model.HeldCheck, was, now []model.HeldCheck) (model.HeldCheck, bool) {
	gone, came := leftOver(w.Rule, was, now), leftOver(w.Rule, now, was)
	if len(gone) != 1 || len(came) != 1 || !sameCommand(gone[0].Command, w.Command) {
		return model.HeldCheck{}, false
	}
	return came[0], true
}

// leftOver is the rows of a rule whose command no row of the same rule in other has.
func leftOver(rule string, rows, other []model.HeldCheck) []model.HeldCheck {
	var out []model.HeldCheck
	for _, r := range rows {
		if r.Rule == rule && !slices.ContainsFunc(other, func(o model.HeldCheck) bool { return o.Rule == rule && sameCommand(o.Command, r.Command) }) {
			out = append(out, r)
		}
	}
	return out
}

// lostOf is what the rows of now that are w's own ask less than w did: nothing where one of them asks as much.
func lostOf(w model.HeldCheck, now []model.HeldCheck) []string {
	lost := []string{"the row is gone"}
	found := false
	for _, n := range now {
		if n.Rule != w.Rule || !sameCommand(n.Command, w.Command) {
			continue
		}
		less := lostBetween(*w.Recorded, n.Recorded)
		if len(less) == 0 {
			return nil
		}
		if !found {
			lost, found = less, true
		}
	}
	return lost
}

// sameCommand is whether two commands are the same words.
func sameCommand(a, b string) bool {
	x, plain := RecordedWords(a)
	y, also := RecordedWords(b)
	return a == b || plain && also && slices.Equal(x, y)
}

// lostBetween is what now asks less than was.
func lostBetween(was model.HeldRecorded, now *model.HeldRecorded) []string {
	if now == nil {
		return []string{"recorded is gone"}
	}
	lost := lostNumbers("recorded.floors", was.Floors, now.Floors)
	lost = append(lost, lostNumbers("recorded.minimums", was.Minimums, now.Minimums)...)
	for _, p := range was.Migrations {
		if !slices.Contains(now.Migrations, p) {
			lost = append(lost, fmt.Sprintf("recorded.migrations: %q is gone", plainWord(p)))
		}
	}
	for _, q := range canon.SortedKeys(was.Queries) {
		lost = append(lost, replaced("recorded.queries."+q, was.Queries[q], now.Queries[q])...)
	}
	lost = append(lost, replaced("recorded.workload", was.Workload, now.Workload)...)
	lost = append(lost, replaced("recorded.design", was.Design, now.Design)...)
	return append(lost, replaced("recorded.folder", was.Folder, now.Folder)...)
}

// lostNumbers is each number of was that now lacks or holds lower.
func lostNumbers(k string, was, now map[string]int64) []string {
	var lost []string
	for _, name := range canon.SortedKeys(was) {
		n, ok := now[name]
		switch {
		case !ok:
			lost = append(lost, fmt.Sprintf("%s: %q is gone", k, plainWord(name)))
		case n < was[name]:
			lost = append(lost, fmt.Sprintf("%s: %q was %d and is %d", k, plainWord(name), was[name], n))
		}
	}
	return lost
}

// replaced is the file at k where now names none or another.
func replaced(k, was, now string) []string {
	if was == "" || was == now {
		return nil
	}
	return []string{fmt.Sprintf("%s: %q is gone", k, plainWord(was))}
}
