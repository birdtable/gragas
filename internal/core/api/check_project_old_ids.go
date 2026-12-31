package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// oldIDAsk is what the ids a project writes are held by: its rulebooks' rules
// as they are now, those its own rules replace among them, its own rules, and
// the comments read of its code. l is as it
// was loaded, its records under the ids they were written with.
type oldIDAsk struct {
	l        project.Loaded
	ask      ProjectAsk
	rules    []model.Rule
	own      []model.Rule
	releases []model.RulebookIdentity
	// today is the release read today, nil where the book is read from a folder
	today    *pinnedRelease
	comments func() commentSeen
	say      func(string) string
}

// oldIDChecks holds what the project writes to a release that moved since the
// merge base: a line of a pin that names a rule by an old id alone is a
// finding, and so is an id that names another rule than it did in the release
// of the merge base's lock. An id of the project's own rules is none of these,
// nor is the id of a rule the release adds. Where the lock holds another
// rulebook than the merge base's, an old id alone is held: a switch keeps a
// line under an id that the rulebook arriving has too. What was not compared is
// said.
func oldIDChecks(ctx context.Context, p port.Ports, in oldIDAsk, out model.ProjectCheck) model.ProjectCheck {
	now := in.l.Records.Lock
	if in.ask.BaseRef == "" || now.ReleaseVersion() == "" {
		return out
	}
	was, read := lockAtMergeBase(ctx, in)
	if !read {
		return out // lockBaseChecks says why
	}
	// book is the rulebook of the word name, and moved says whether that has
	// another release, or none, in the merge base's lock
	book := func(name string) string {
		if before, _, later := strings.Cut(name, ":"); later {
			return before
		}
		return now.First().Release
	}
	moved := func(name string) bool {
		held := book(name)
		return !slices.ContainsFunc(was.Rulebooks, func(b model.LockRulebook) bool {
			return b.Release == held && slices.ContainsFunc(now.Rulebooks, func(n model.LockRulebook) bool { return n.Release == held && n.Version == b.Version })
		})
	}
	if !slices.ContainsFunc(now.Rulebooks, func(b model.LockRulebook) bool { return moved(b.Release + ":") }) {
		return out
	}
	others, unread := anotherRule(ctx, p, in, was, book, moved)
	if unread != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether an id the project writes names another rule than in the release of the merge base was not checked: " + unread})
	}
	found := map[string]bool{}
	finding := func(where, msg, fix string) {
		if !found[where+msg] {
			found[where+msg] = true
			out.Findings = append(out.Findings, gateFinding(model.GateUpgradeOwed, where, in.l.PinPath, 0, where+" "+msg, fix))
		}
	}
	told := map[string]bool{}
	for _, o := range others {
		told[o.where] = true
		finding(o.where, o.msg, "take it out, and write it anew for the rule meant")
	}
	pins := append([]project.PackagePin{{Path: in.l.PinPath, Pin: in.l.Pin}}, in.l.Packages...)
	for _, m := range project.LineMoves(in.rules, "", pins) {
		word := m.Was
		if m.Rulebook != "" {
			word = m.Rulebook + ":" + word
		}
		// a line whose id went to another rule is not told to write that one
		if where := fmt.Sprintf("the %s on line %d of %s", m.What, m.Line, m.File); moved(word) && !told[where] {
			finding(where, "names a rule by an old id alone, "+in.say(m.Was), "write "+string(m.To)+" in its place")
		}
	}
	return out
}

// otherRead is a place of the project that writes an id which names another
// rule than it did.
type otherRead struct{ where, msg string }

// anotherRule are the places of the project whose id names another rule than in
// the release of the lock of the merge base, was, and why they could not be
// told, "" where they were. book is the rulebook of a word, and moved says
// whether that has another release than was holds.
func anotherRule(ctx context.Context, p port.Ports, in oldIDAsk, was model.LockRecord, book func(string) string, moved func(string) bool) ([]otherRead, string) {
	if len(was.Rulebooks) == 0 {
		return nil, ""
	}
	named, base, err := namedAtBase(ctx, p, in, was)
	if err != nil {
		return nil, in.say(err.Error())
	}
	var out []otherRead
	old := bornIn(base.book().Rules, was.First().Release)
	same := sameAsWritten(base, in.today, in.releases)
	is := bornIn(in.rules, in.l.Records.Lock.First().Release)
	for _, n := range named {
		to, other := project.Reached(old, is, same, n.name)
		if !other || !moved(n.name) || slices.ContainsFunc(in.own, func(r model.Rule) bool { return string(r.ID) == n.name }) {
			continue
		}
		current := slices.ContainsFunc(is, func(r model.Rule) bool { return string(r.ID) == n.name })
		added := current && !slices.ContainsFunc(old, func(r model.Rule) bool { return hasID(r, model.RuleID(n.name)) })
		arrived := !slices.ContainsFunc(was.Rulebooks, func(b model.LockRulebook) bool { return b.Release == book(n.name) })
		if added || current && arrived {
			continue
		}
		out = append(out, otherRead{n.where, "names " + in.say(n.name) + ", which is read as " + string(to) + ", another rule than in the release of the merge base"})
	}
	return out, ""
}

// lockAtMergeBase is the lock the merge base holds, empty where it holds none,
// and false where that cannot be read.
func lockAtMergeBase(ctx context.Context, in oldIDAsk) (model.LockRecord, bool) {
	file := besidePin(in.l, project.LockPath)
	data, why, _, linked := fileAtBase(ctx, in.l, file, in.ask)
	switch {
	case why != "" || linked != "":
		return model.LockRecord{}, false
	case data == nil:
		return model.LockRecord{}, true
	}
	was, err := project.ReadLockRecord(file, data)
	return was, err == nil
}

// bornIn is rules with each that names no rulebook it was born in given the one
// that has it, first being the name of a rulebook that stands alone: the rules
// two rulebooks each have of their own are told apart by it.
func bornIn(rules []model.Rule, first string) []model.Rule {
	out := slices.Clone(rules)
	for i, r := range out {
		switch {
		case r.From != "":
		case len(r.Books) > 0:
			out[i].From = r.Books[0]
		default:
			out[i].From = first
		}
	}
	return out
}

// namedAtBase are the ids the project writes, and the release the lock of the
// merge base, was, holds. The release is read only where the project writes an
// id to compare with it.
func namedAtBase(ctx context.Context, p port.Ports, in oldIDAsk, was model.LockRecord) ([]namedInProject, pinnedRelease, error) {
	from := namedFrom{l: in.l, packages: in.l.Packages}
	if err := ledgerOf(p, in.ask.NamesFile, in.ask.Files.Baselines, &from); err != nil {
		return nil, pinnedRelease{}, err
	}
	seen := in.comments()
	if seen.why != "" {
		return nil, pinnedRelease{}, errors.New(seen.why)
	}
	exempt, err := namedInExemptions(p.Tree, in.l)
	if err != nil {
		return nil, pinnedRelease{}, err
	}
	named := slices.Concat(namedInPins(from), namedInRules(in.own), namedInRecords(from), exempt, commentWords(seen.found, in.say))
	if len(named) == 0 {
		return nil, pinnedRelease{}, nil
	}
	c := &placedCheck{l: in.l, ask: in.ask}
	at, err := c.atBase(ctx, p.FileNames, was)
	if err != nil {
		return nil, pinnedRelease{}, err
	}
	base, err := heldAtLock(ctx, p, at, in.ask)
	if err != nil {
		return nil, pinnedRelease{}, err
	}
	return named, base, nil
}
