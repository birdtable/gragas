package coreapi

// What an upgrade leaves waiting (spec S39, S40): the entries of the two
// releases, read as the builds of the project would have them, and the rows of
// the next lock made from how they differ.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// heldRules are the rows of the next lock: those that stand, where the release
// stays, else what the move from from to the release of in makes of them over
// the tools of files. Both releases are read and ranked by the plugins own
// opens, the next release's; where one of those waits for its yes none is
// opened, and the rows stand in a plan that can't be applied.
func (w *upgradeWrite) heldRules(ctx context.Context, own ownSettings, from, to pinnedRelease, in projectBooked, files toPlace) (_ []model.LockWait, err error) {
	r := w.r
	// a switch applies the whole of the rulebook it moves to under its own yes
	// (S28): no row of the rulebook left stands, and those of the rulebooks that
	// stay, in a pin of several, go on waiting
	if r.word == switchWord {
		if r.several == nil {
			return nil, nil
		}
		kept := project.KeptWaits(r.lock.Waits, from.book().Rules, in.book.Rules, r.several.left(), to.pin.rulebook)
		return refilled(kept, in.book, in.pinned), nil
	}
	held := own.release != nil && len(own.release.open) > 0
	if w.listed && held {
		// nothing is built of a release with texts held back: the rows of the
		// rules that stay go on, and none of a rulebook taken out
		return refilled(project.KeptWaits(r.lock.Waits, from.book().Rules, in.book.Rules, "", ""), in.book, in.pinned), nil
	}
	if !w.listed && (held || to.pin.version == r.lock.ReleaseVersion()) {
		return r.lock.Waits, nil
	}
	// what was in force under an answer of the pin stays in force: the old
	// release is settled by the pin it was held under
	then := r.l
	then.Pin.Same = nil
	base, _, _, err := booksAgree(ctx, port.Ports{Plugins: own.plugins}, then, w.by.On, project.PairedWhere(from.book(), r.l.Pin.Same))
	if err != nil {
		return nil, own.unopened(fmt.Errorf("the release the lock holds: %w", err))
	}
	first := r.lock.First().Release
	old, is := ofBook(from.book().Rules, first), ofBook(in.book.Rules, first)
	if w.listed {
		// every rulebook is joined anew, so a rule of any may be named anew
		old, is = tagged(from.book().Rules, w.sole[0]), tagged(in.book.Rules, w.sole[1])
	}
	renamed := project.IDsAfter(old, is, sameAcross(from, to))
	// a place the pin names that the old release does not declare filled
	// nothing there
	pinned := r.l.Pin.Places
	if _, unfit := newPlaceFill(base, pinned); unfit != nil {
		pinned = nil
	}
	read := settingsRead{plugins: own.plugins, root: own.at, tools: files.tools(), targets: files.targets,
		leftOut: in.leftOut, renamed: renamed}
	// what a line of take names is by the release's own tags, so each release
	// leaves out its own
	lines := r.l.WithPackages(in.packages).Pin
	read.leftOut = pinLeftOut(base, r.l.Folder, project.TakeOf(lines, base.Rules), lines.Skips, w.by.On)
	// an own rule belongs to no version, so it never waits and no row holds
	// what one says: both releases are read without them
	in.book.Rules = releaseRules(in.book.Rules)
	was, err := read.of(ctx, projectBooked{book: base, pinned: pinned, units: in.units,
		parted: partedBy(base, r.l.Folder, project.TakeOf(lines, base.Rules), lines.Skips, w.by.On)})
	if err != nil {
		return nil, own.unopened(fmt.Errorf("the release the lock holds: %w", err))
	}
	followed, came := followedOld(old, read.leftOut, in.units), arrivedRules(old, is)
	read.renamed, read.leftOut = nil, in.leftOut
	now, err := read.of(ctx, in)
	if err != nil {
		return nil, own.unopened(err)
	}
	if err := inForceApart(refilled(r.lock.Waits, in.book, in.pinned), renamed, followed, came, was); err != nil {
		return nil, err
	}
	standing := renamedRows(refilled(r.lock.Waits, in.book, in.pinned), renamed, old, followed, came)
	ranks := newRankers(own.plugins, own.at).reading(in.book.Identity)
	defer func() { err = errors.Join(err, ranks.close()) }()
	rank := ranks.of(ctx)
	order := waitOrder(rank)
	out := project.NextWaits(standing, was, now, order, w.by.On)
	if ranks.err != nil {
		return nil, own.unopened(ranks.err)
	}
	return out, nil
}

// tagged are rules as a join writes them: those of a single release, which name
// no rulebook, are of the one named.
func tagged(rules []model.Rule, book string) []model.Rule {
	out := slices.Clone(rules)
	for i := range out {
		if len(out[i].Books) == 0 {
			out[i].Books = []string{book}
		}
	}
	return out
}

// waitOrder says of the two settings of an entry whether next is looser than
// held, or neither tighter, by the rank of the entry's tool.
func waitOrder(rank func(string) link.Rank) func(project.WaitEntry, model.LockSetting, model.LockSetting) (bool, bool) {
	return func(e project.WaitEntry, held, next model.LockSetting) (looser, changed bool) {
		as := func(s model.LockSetting) model.Binding {
			return model.Binding{Tool: e.Tool, Target: e.Target, Key: e.Key, Severity: s.Severity, Value: s.Value, Options: s.Options}
		}
		// Tighten tells only of a next that is the same or tighter, so each
		// direction is asked, and a pair neither can tell of is changed
		tighter := func(from, to model.LockSetting) bool {
			same, against := link.Tighten(rank(e.Tool), as(from), as(to))
			return !same && against == nil
		}
		looser = tighter(next, held)
		return looser, !looser && !tighter(held, next)
	}
}

// todaysWaits are waits with each row of two rulebooks' release waiting for
// what now, the settings the pin gives today, has at its entry: a line of the
// pin written since the lock changes what comes into force. A row whose entry
// is at what it holds waits no more. book is the release.
func todaysWaits(ctx context.Context, plugins port.Plugins, root model.Root, book model.Book, waits []model.LockWait, now map[project.WaitEntry]model.LockSetting) (_ []model.LockWait, err error) {
	if !ofSeveral(book) {
		return waits, nil
	}
	ranks := newRankers(plugins, root).reading(book.Identity)
	defer func() { err = errors.Join(err, ranks.close()) }()
	order := waitOrder(ranks.of(ctx))
	out := make([]model.LockWait, 0, len(waits))
	for _, w := range waits {
		e := waitEntryOf(w)
		set, has := now[e]
		if has && w.Held != nil && project.SameSetting(*w.Held, set) {
			continue
		}
		if has && !project.SameSetting(set, w.Waiting) {
			w.Waiting, w.Looser, w.Changed = set, false, false
			if w.Held != nil && w.Held.Severity != model.SeverityOff {
				w.Looser, w.Changed = order(e, *w.Held, set)
			}
		}
		out = append(out, w)
	}
	return out, ranks.err
}

// ofSeveral is whether book is joined from several rulebooks.
func ofSeveral(book model.Book) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return len(r.Books) > 0 })
}

// releaseRules are rules without the project's own.
func releaseRules(rules []model.Rule) []model.Rule {
	return slices.DeleteFunc(slices.Clone(rules), func(r model.Rule) bool { return r.Own })
}

// ofBook are the release's own rules, each said to be of the rulebook name
// where no join says whose it is: the book of a pin of one.
func ofBook(rules []model.Rule, name string) []model.Rule {
	out := releaseRules(rules)
	for i := range out {
		if len(out[i].Books) == 0 {
			out[i].Books = []string{name}
		}
	}
	return out
}

// idsOf are the ids the rule id has after a move, id where the move says none.
func idsOf(renamed map[model.RuleID][]model.RuleID, id model.RuleID) []model.RuleID {
	if ids, ok := renamed[id]; ok {
		return ids
	}
	return []model.RuleID{id}
}

// followedOld are the rules of old the project follows: not left out of the
// whole of it by a line of take or skip, and met by a unit. Only one of these
// can have been in force.
func followedOld(old []model.Rule, leftOut []plugin.RuleLeftOut, units []unit) []model.Rule {
	met := followedBy(units)
	return slices.DeleteFunc(slices.Clone(old), func(r model.Rule) bool {
		return !met(r) || slices.ContainsFunc(leftOut, func(l plugin.RuleLeftOut) bool { return l.Rule == string(r.ID) && len(l.Folders) == 0 })
	})
}

// renamedRows are waits, each under every id its rule has after a move from the
// rules old to now. followed are those of old the project follows: the row of
// another of old is passed over, as it has nothing in force. A row goes to an id only where every rule of old that has
// the id now, and bound the row's entry, waited there: where one was in force
// the rule stays in force. Where one was not new, a row that holds nothing in
// force holds its entry off, so the rule keeps its level, and of rows that meet
// at one entry the one that holds most stands. No row goes to a rule of a
// rulebook that arrives, which a move takes whole.
func renamedRows(waits []model.LockWait, renamed map[model.RuleID][]model.RuleID, old, followed []model.Rule, came map[model.RuleID]bool) []model.LockWait {
	unfollowed := unfollowedIDs(old, followed)
	waiting := rowsByEntry(waits)
	inForce := func(w model.LockWait, id model.RuleID) bool {
		return slices.ContainsFunc(followed, func(r model.Rule) bool {
			at := waitEntryOf(w)
			at.Rule = r.ID
			_, waits := waiting[at]
			return !waits && slices.Contains(idsOf(renamed, r.ID), id) && binds(model.Book{Rules: []model.Rule{r}}, model.LockWait{Rule: r.ID, Tool: w.Tool, Target: w.Target, Key: w.Key})
		})
	}
	notNew := oldInForce(waits, renamed, followed)
	var out []model.LockWait
	taken := map[project.WaitEntry]int{}
	for _, w := range waits {
		if unfollowed[w.Rule] {
			continue
		}
		for _, id := range idsOf(renamed, w.Rule) {
			if came[id] || inForce(w, id) {
				continue
			}
			row := w
			row.Rule = id
			if row.Held == nil && notNew[id] {
				row.Held = &model.LockSetting{Severity: model.SeverityOff}
			}
			switch at, met := taken[waitEntryOf(row)]; {
			case !met:
				taken[waitEntryOf(row)] = len(out)
				out = append(out, row)
			case holdsMore(row, out[at]):
				out[at] = row
			}
		}
	}
	return out
}

// unfollowedIDs are the ids of the rules of old that followed lacks.
func unfollowedIDs(old, followed []model.Rule) map[model.RuleID]bool {
	out := map[model.RuleID]bool{}
	for _, r := range old {
		out[r.ID] = true
	}
	for _, r := range followed {
		delete(out, r.ID)
	}
	return out
}

// oldInForce are the ids after a move that a rule of old which was not new has
// then: new is a rule with rows of waits none of which holds anything in force,
// as WaitingLevels reads it.
func oldInForce(waits []model.LockWait, renamed map[model.RuleID][]model.RuleID, old []model.Rule) map[model.RuleID]bool {
	isNew := map[model.RuleID]bool{}
	for _, w := range waits {
		was, seen := isNew[w.Rule]
		isNew[w.Rule] = (was || !seen) && w.Held == nil
	}
	out := map[model.RuleID]bool{}
	for _, r := range old {
		if !isNew[r.ID] {
			for _, id := range idsOf(renamed, r.ID) {
				out[id] = true
			}
		}
	}
	return out
}

// holdsMore is whether the row a holds more in force than b: a value before
// off, and off before nothing.
func holdsMore(a, b model.LockWait) bool {
	rank := func(w model.LockWait) int {
		switch {
		case w.Held == nil:
			return 0
		case w.Held.Severity == model.SeverityOff:
			return 1
		}
		return 2
	}
	return rank(a) > rank(b)
}
