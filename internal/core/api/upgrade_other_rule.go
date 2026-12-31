package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// otherRuleStop refuses an upgrade after which a line or a record of the
// project would name another rule than the one it was written for, by the
// rule's id or an old one. A replaces or a tightens of the project's own rule
// that names, by its own id, a rule the release adds is taken: it goes in one
// commit with the upgrade.
func (w upgradeWrite) otherRuleStop(ctx context.Context, got upgradeGot) error {
	from, named, err := w.writtenNames(ctx, got)
	if err != nil {
		return err
	}
	// check takes the id of an added rule in the own folder, and so does this
	written := namedInRules(from.own)
	var reached []string
	for _, n := range named {
		if slices.Contains(written, n) && addedRule(got.from.book().Rules, got.to.book().Rules, n.name) {
			continue
		}
		if to, other := project.Reached(got.from.book().Rules, got.to.book().Rules, sameAcross(got.from, got.to), n.name); other {
			line := fmt.Sprintf("%s names %s, which would be read as %s", n.where, w.r.said.say(n.name), w.r.said.say(string(to)))
			if !slices.Contains(reached, line) {
				reached = append(reached, line)
			}
		}
	}
	if len(reached) == 0 {
		return nil
	}
	return refusedUpgrade(advise("take out what is named, run "+w.r.command()+" again and write it anew for the rule meant; a release between the two may be moved to first with --to"),
		"after the upgrade these would name another rule than the one each was written for: %s", strings.Join(reached, "; "))
}

// writtenNames are the ids the project writes, and where it writes each. An own
// rule of the project with the id of a rule moved to is refused.
func (w upgradeWrite) writtenNames(ctx context.Context, got upgradeGot) (namedFrom, []namedInProject, error) {
	none := namedFrom{}
	from := namedFrom{l: w.r.l, packages: w.packages}
	// the pin whole: a later rulebook's take is named by its entry
	if s := w.r.several; s != nil {
		from.l.Pin = s.whole.Pin
	}
	// the lines of the project's pin as it was written, before a followed one went
	if w.changesWere != nil {
		from.l.Pin.Changes = w.changesWere
	}
	var err error
	if from.packages == nil {
		if from.packages, err = packagePins(ctx, w.r, from.l, got.to.book()); err != nil {
			return none, nil, err
		}
	}
	if from.own, err = switchOwnRules(ctx, w.r, from.l); err != nil {
		return none, nil, err
	}
	if own, held, taken := ownIDTaken(from.own, got.to.book().Rules); taken {
		return none, nil, refusedUpgrade(advise("give your rule "+w.r.said.say(string(own))+" another id, and run "+w.r.command()+" again"),
			"the release moved to has the id of your own rule %s on its rule %s", w.r.said.say(string(own)), w.r.said.say(string(held)))
	}
	if err := ledgerOf(w.r.p, w.r.ask.NamesFile, w.r.ask.Files.Baselines, &from); err != nil {
		return none, nil, err
	}
	named, err := w.namedIn(from)
	return from, named, err
}

// addedRule is whether name is the id of a rule of now that no rule of old has,
// as its id or an old one.
func addedRule(old, now []model.Rule, name string) bool {
	id := model.RuleID(name)
	return slices.ContainsFunc(now, func(r model.Rule) bool { return r.ID == id }) &&
		!slices.ContainsFunc(old, func(r model.Rule) bool { return hasID(r, id) })
}

// ownIDTaken is the first of the project's own rules whose id a rule of rules
// has, as its id or an old one, and that rule.
func ownIDTaken(own, rules []model.Rule) (mine, held model.RuleID, taken bool) {
	for _, o := range own {
		i := slices.IndexFunc(rules, func(r model.Rule) bool { return r.ID == o.ID || slices.Contains(r.Aliases, o.ID) })
		if i >= 0 {
			return o.ID, rules[i].ID, true
		}
	}
	return "", "", false
}

// ledgerOf reads into from the weaker lines and old findings that the project
// of l records in the file beside its pin called name, none where it records
// none.
func ledgerOf(p port.Ports, namesFile, name string, from *namedFrom) error {
	file := besidePin(from.l, name)
	if file == "" {
		return nil
	}
	ledger, err := projectFile(p.Tree, from.l.Root, file)
	if err != nil || !ledger.exists {
		return err
	}
	if from.record, err = parseRecord(p.Owned, namesFile, ledger.file, ledger.data); err != nil {
		return projectNotReady(err)
	}
	from.ledger, from.findings = ledger.file, from.record.Findings
	return nil
}

// judged refuses a move that would read a line as another rule, and then
// judges the lines of change: by the release moved to, which reads them as it
// names its rules.
func (w *upgradeWrite) judged(ctx context.Context, values *valuesAsked, got upgradeGot) error {
	if err := w.otherRuleStop(ctx, got); err != nil {
		return err
	}
	return w.judgeChanges(values, got.from, got.to)
}

// placedOn builds the release moved to, and asks again with the code's comments,
// which the build reads.
func (w *upgradeWrite) placedOn(ctx context.Context, got upgradeGot) error {
	if err := w.place(ctx, got.from, got.to); err != nil {
		return err
	}
	return w.otherRuleStop(ctx, got)
}

// sameAcross is link.Across of the releases from and to, judged on their rules
// as written: a private rulebook's texts held back would make two rules alike.
func sameAcross(from, to pinnedRelease) project.SameRule {
	return sameAsWritten(from, &to, releaseIdentities(to))
}

// sameAsWritten is sameAcross where today's book may be no release, its
// rulebooks being came: today's rules are then taken as they are shown, and the
// ones of from as written, so a held text is never matched with a held one.
func sameAsWritten(from pinnedRelease, to *pinnedRelease, came []model.RulebookIdentity) project.SameRule {
	same := link.Across(releaseIdentities(from), came)
	was, now := rulesWritten(from), func(r model.Rule) model.Rule { return r }
	if to != nil {
		now = rulesWritten(*to)
	}
	return func(a, b model.Rule) bool { return same(was(a), now(b)) }
}

// rulesWritten answers, for a rule of got that is shown with texts held back, the
// rule as its release writes it, under the names the shown one has.
func rulesWritten(got pinnedRelease) func(model.Rule) model.Rule {
	written := map[model.RuleID]model.Rule{}
	if len(got.entries) == 0 {
		for _, r := range got.whole.Unshown().Rules {
			written[r.ID] = r
		}
	}
	for i, e := range got.entries {
		for _, r := range e.whole.Unshown().Rules {
			id := r.ID
			if i < len(got.ids) {
				if now := got.ids[i][id]; now != "" {
					id = now
				}
			}
			written[id] = r
		}
	}
	return func(shown model.Rule) model.Rule {
		r, ok := written[shown.ID]
		if !ok || !shown.Held {
			return shown
		}
		r.ID, r.From, r.Aliases, r.Books, r.Own = shown.ID, shown.From, shown.Aliases, shown.Books, shown.Own
		return r
	}
}

// releaseIdentities are the identities of the rulebooks of got, one for each entry
// of a join.
func releaseIdentities(got pinnedRelease) []model.RulebookIdentity {
	if len(got.entries) == 0 {
		return []model.RulebookIdentity{got.book().Identity}
	}
	out := make([]model.RulebookIdentity, len(got.entries))
	for i, e := range got.entries {
		out[i] = e.book().Identity
	}
	return out
}
