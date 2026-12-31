package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// listReleases are the releases of a changed list: joined before and after,
// and those of the entry the files are written for, was being none where it
// came.
type listReleases struct{ from, to, was, one pinnedRelease }

// listGot is the plan's input for a changed list.
func (r upgradeRead) listGot(ctx context.Context, rs listReleases, in listReading) (upgradeGot, error) {
	name, version := r.l.Pin.Rulebook, r.l.Pin.Version
	code, err := answerCode(name, version,
		project.CodeAsk{Recorded: r.l.Pin.Publishers, Given: r.publishers, Was: codeOf(rs.was.code), Code: codeOf(rs.one.code)}, r.say)
	if err != nil {
		return upgradeGot{}, err
	}
	in.l.Records = in.rec
	input := project.UpgradeInput{
		Rulebook: name, From: version, To: version,
		Old: rs.from.book().Rules, New: rs.to.book().Rules,
		OldScopes: unitScopes(ctx, r.p, in.l, r.ask, rs.from.book()), NewScopes: unitScopes(ctx, r.p, in.l, r.ask, rs.to.book()),
		OldCode: code.ask.Was, NewCode: code.ask.Code,
		Withdrawn: "no release moves", Chosen: "the one the pin names", Say: r.say, NoLogin: sayNoLogin,
		Engine: engineLines(rs.one.held, r.ask.Engine, r.said.say), Taken: len(code.answer.Taken),
		Fingerprint: rs.one.held.Hash,
		Several:     listLines(in, rs, r.say),
	}
	input.OtherTools = otherTools(rs.from.book(), rs.to.book(), input.OldScopes, input.NewScopes)
	if code.moves() {
		input.Publishers = &project.PublishersMove{File: r.l.PinPath, From: r.l.Pin.Publishers, To: code.answer.Publishers}
	}
	return upgradeGot{in: input, code: code, from: rs.from, to: rs.to, one: rs.one, place: r.lock.First().Package}, nil
}

// listLines is what the plan says of the rulebook that comes or goes.
func listLines(in listReading, rs listReleases, say func(string) string) []string {
	if len(in.move.Came) > 0 {
		e := in.l.Pin.Entries()[in.move.Came[0]]
		return []string{"the rulebook " + say(e.Rulebook) + " comes, at release " + say(e.Version) + ": every other rulebook keeps its release"}
	}
	gone := in.move.Gone[0].Release
	of := []model.Rule{}
	for _, r := range rs.from.book().Rules {
		if slices.Equal(r.Books, []string{gone}) {
			of = append(of, r)
		}
	}
	ids := func(rules []model.Rule) string {
		var out []string
		for _, r := range rules {
			out = append(out, say(string(r.ID)))
		}
		return strings.Join(out, ", ")
	}
	out := []string{"the rulebook " + say(gone) + " goes: every other rulebook keeps its release"}
	if in.unread {
		return append(out, "release "+say(in.move.Gone[0].Version)+" of "+say(gone)+" could not be read: its rules, locked ones among them, are not named")
	}
	if len(of) > 0 {
		out = append(out, "the rules that go with it: "+ids(of))
	}
	var locked []model.Rule
	for _, k := range project.LockedRules(in.l.Pin, rs.from.book(), of, "") {
		locked = append(locked, k.Rule)
	}
	if len(locked) > 0 {
		out = append(out, "locked among them: "+ids(locked))
	}
	if free := lockedByAlone(in.l.Pin, rs.from.book(), gone); len(free) > 0 {
		out = append(out, "rules that stay and are locked no more, as only "+say(gone)+" locked them: "+ids(free))
	}
	return out
}

// lockedByAlone are the rules that stay, being another rulebook's too, and that
// no rulebook but gone locked.
func lockedByAlone(pin model.Pin, book model.Book, gone string) []model.Rule {
	var shared []model.Rule
	for _, r := range book.Rules {
		if len(r.Books) > 1 && slices.Contains(r.Books, gone) {
			shared = append(shared, r)
		}
	}
	locks := book.Locks
	if len(locks) == 0 {
		locks = book.Identity.LockedBy(pin.Rulebook)
	}
	rest := book
	rest.Locks = slices.DeleteFunc(slices.Clone(locks), func(b model.BookLock) bool { return b.Of == gone || b.Of == "" && b.Rulebook == gone })
	still := map[model.RuleID]bool{}
	// with no lock left, LockedRules would read the release's own again
	if len(rest.Locks) > 0 {
		for _, k := range project.LockedRules(pin, rest, shared, "") {
			still[k.Rule.ID] = true
		}
	}
	var out []model.Rule
	for _, k := range project.LockedRules(pin, book, shared, "") {
		if !still[k.Rule.ID] && !slices.ContainsFunc(out, func(r model.Rule) bool { return r.ID == k.Rule.ID }) {
			out = append(out, k.Rule)
		}
	}
	return out
}

// listLines refuses the move while a line of a pin names a rule that goes, or
// would name other rules once the list is changed.
func (w *upgradeWrite) listLines(ctx context.Context, got upgradeGot, in listReading) error {
	l := w.r.l
	packages, err := packagePins(ctx, w.r, l, got.to.book())
	if err != nil {
		return err
	}
	l.Packages = packages
	lines := namingLines(l, nil)
	stays := l.Pin.Entries()
	// the first entry that the move did not bring
	first := 0
	for slices.Contains(in.move.Came, first) {
		first++
	}
	from, to := booked(got.from, stays[first].Rulebook), booked(got.to, l.Pin.Rulebook)
	mend := advise("take the line out, or name another rule, and run gragas upgrade again")
	if in.firstUnread() {
		for _, k := range lines {
			if err := w.unshown(fmt.Sprintf("the %s on line %d of %s", k.What, k.Line, k.File), k.Name, got.to.book().Rules, l.Pin.Rulebook); err != nil {
				return err
			}
		}
	}
	if line, unknown := project.Unknown(to.book().Rules, lines); in.unread && unknown {
		return refusedUpgrade(mend, "%s line %d: the line of %s names no rule that stays, and the rulebook taken out could not be read", line.File, line.Line, line.What)
	}
	if line, was, gone := project.Unnamed(from.book().Rules, to.book().Rules, lines); gone {
		if len(l.Pin.More) == 0 && was[0].Book == l.Pin.Rulebook {
			return refusedUpgrade(advise("take the line out, run gragas upgrade, and write it again for "+w.r.say(was[0].ID)),
				"%s line %d: the line of %s names %s, and a project of one rulebook names its rules without the rulebook", line.File, line.Line, line.What, w.r.say(fmt.Sprint(was[0])))
		}
		return refusedUpgrade(mend,
			"%s line %d: the line of %s names %s, which goes with the rulebook taken out", line.File, line.Line, line.What, w.r.say(fmt.Sprint(was[0])))
	}
	listed := func(at project.BookRule) (project.BookRule, bool) {
		return at, slices.ContainsFunc(stays, func(e model.PinEntry) bool { return e.Rulebook == at.Book })
	}
	return reboundStop(w.r, path.Base(l.PinPath), lines, from, to, listed)
}

// booked is r with its rules named as name's where they are named as no
// rulebook's, which the release of one rulebook alone does.
func booked(r pinnedRelease, name string) pinnedRelease {
	book := r.book()
	book.Rules = slices.Clone(book.Rules)
	for i := range book.Rules {
		if len(book.Rules[i].Books) == 0 {
			book.Rules[i].Books = []string{name}
		}
	}
	r.built = &book
	return r
}

// alone is all with the move of a changed list, which is of the pin as a whole
// and so of no folder under it.
func (r upgradeRun) alone(all upgradingAll, listed upgrading) upgradingAll {
	all.each = []upgrading{listed}
	if r.ua.seen != nil {
		r.ua.seen(all)
	}
	return all
}
