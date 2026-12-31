package coreapi

// What a changed list of rulebooks does to the ids the project and its lock
// write (spec S3, S39). The first rulebook of the pin writes its rules by the
// id alone, so where it goes the next one takes those ids.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// firstGone is whether the move takes out the rulebook the lock holds first.
func (in listReading) firstGone() bool {
	return in.gone().Release != "" && in.gone().Release == in.rec.Lock.First().Release
}

// firstUnread is whether that rulebook's release could not be read either, so
// what each id alone stood for is not known.
func (in listReading) firstUnread() bool { return in.unread && in.firstGone() }

// waitsAfter are the rows of waits where a rulebook taken out went unread,
// named as the releases that were read name them: rules are their rules, and
// first is the first of them.
func (in listReading) waitsAfter(waits []model.LockWait, rules []model.Rule, first string) ([]model.LockWait, error) {
	if !in.unread {
		return waits, nil
	}
	gone := in.gone().Release
	if in.firstGone() {
		// the first rulebook's rows are written by the id alone
		gone = ""
	}
	return waitsUnread(waits, in.after(rules, first), gone, first, in.say)
}

// after are the rules of rules that may be one with a rule written under the
// name of the rulebook taken out: those whose first rulebook comes after it in
// the lock. A join looks back only, so a rule it shares with one before stands
// under that one's name. A release read alone names no rulebook, and first is
// whose it is.
func (in listReading) after(rules []model.Rule, first string) []model.Rule {
	rows := in.rec.Lock.Rulebooks
	at := slices.IndexFunc(rows, func(r model.LockRulebook) bool { return r.Release == in.gone().Release })
	return slices.DeleteFunc(slices.Clone(rules), func(r model.Rule) bool {
		owner := first
		if len(r.Books) > 0 {
			owner = r.Books[0]
		}
		return !slices.ContainsFunc(rows[at+1:], func(row model.LockRulebook) bool { return row.Release == owner })
	})
}

// cameHash is the hash of the release the move brings, "" where it brings none.
func (in listReading) cameHash(got upgradeGot) string {
	if len(in.move.Came) == 0 {
		return ""
	}
	return got.one.held.Hash
}

// aRuleHas is whether a rule of rules has the id, as its own or an old one.
func aRuleHas(rules []model.Rule, id model.RuleID) bool {
	return slices.ContainsFunc(rules, func(r model.Rule) bool { return hasID(r, id) })
}

// waitsUnread are the rows of waits after a rulebook went unread: gone is the
// name its rows are written under, "" where it was the first, rules are those of
// the rulebooks that stay that may be one with a rule of it, and first is the one
// that names its rules among them by the id alone. A row of another rulebook
// stays, named as first writes it where it is first's. A row of gone goes, unless
// a rule of rules has its id, whatever rulebook either is written under: that may
// be a rule the two shared, so unless each such rule has a row of its own for the
// same setting, the move is refused, since to drop the row would bring what it
// holds back into force unasked.
func waitsUnread(waits []model.LockWait, rules []model.Rule, gone, first string, say func(string) string) ([]model.LockWait, error) {
	local := func(id model.RuleID) model.RuleID {
		_, rest, _ := id.Booked()
		return rest
	}
	ofGone := func(id model.RuleID) bool {
		book, _, _ := id.Booked()
		return book == gone
	}
	named := func(id model.RuleID) model.RuleID {
		if book, rest, later := id.Booked(); later && book == first {
			return rest
		}
		return id
	}
	renamed := func(s model.LockSetting) model.LockSetting {
		s.Filled = slices.Clone(s.Filled)
		for i := range s.Filled {
			s.Filled[i].Rule = named(s.Filled[i].Rule)
		}
		return s
	}
	own := func(r model.Rule, w model.LockWait) bool {
		return slices.ContainsFunc(waits, func(o model.LockWait) bool {
			return !ofGone(o.Rule) && hasID(r, named(o.Rule)) && o.Tool == w.Tool && o.Target == w.Target && o.Key == w.Key
		})
	}
	var out []model.LockWait
	for _, w := range waits {
		if ofGone(w.Rule) {
			id := local(w.Rule)
			if slices.ContainsFunc(rules, func(r model.Rule) bool {
				has := local(r.ID) == id || slices.ContainsFunc(r.Aliases, func(a model.RuleID) bool { return local(a) == id })
				return has && !own(r, w)
			}) {
				return nil, refusedUpgrade(advise("put the release of the rulebook taken out where it can be read, and run gragas upgrade again"),
					"a change of %s waits, which the rulebook that could not be read may share: taking it out would bring the change into force unasked", say(string(w.Rule)))
			}
			continue
		}
		w.Rule, w.Waiting = named(w.Rule), renamed(w.Waiting)
		if w.Held != nil {
			held := renamed(*w.Held)
			w.Held = &held
		}
		out = append(out, w)
	}
	return out, nil
}

// unshown refuses the name written at where when the first rulebook went unread
// and the name stands for a rule of rules: written by the id alone it was that
// rulebook's, and written with first's name it is read no more.
func (w *upgradeWrite) unshown(where, name string, rules []model.Rule, first string) error {
	book, local, later := model.RuleID(name).Booked()
	if later && book != first || !aRuleHas(rules, local) {
		return nil
	}
	mend := advise("take it out, run gragas upgrade again, and write it anew for the rule meant")
	if later {
		return refusedUpgrade(mend, "%s names %s, and that rulebook comes first now, which names its rules by the id alone", where, w.r.said.say(name))
	}
	return refusedUpgrade(mend, "%s names %s: a move never changes what a line names, and the rulebook taken out could not be read, so the id alone may have been its rule", where, w.r.said.say(name))
}

// listNamed refuses the move where another rulebook comes to be first, so the
// ids written alone are its own, and an id the project writes outside the pins'
// lines would be another rule's: in a skip comment, an exemption, a record, an
// own rule or a take.
func (w *upgradeWrite) listNamed(ctx context.Context, got upgradeGot, in listReading) error {
	if in.l.Pin.Rulebook == in.rec.Lock.First().Release {
		return nil
	}
	from, named, err := w.writtenNames(ctx, got)
	if err != nil {
		return err
	}
	old, now := booked(got.from, w.sole[0]), booked(got.to, w.sole[1])
	stays := func(at project.BookRule) (project.BookRule, bool) {
		return at, slices.ContainsFunc(from.l.Pin.Entries(), func(e model.PinEntry) bool { return e.Rulebook == at.Book })
	}
	// the lines of the root pin are judged with the plan, and an entry's take
	// moves with its entry
	ofRoot := " of " + from.l.PinPath
	for _, n := range named {
		if strings.HasSuffix(n.where, ofRoot) {
			continue
		}
		if in.firstUnread() {
			if err := w.unshown(n.where, n.name, got.to.book().Rules, from.l.Pin.Rulebook); err != nil {
				return err
			}
			continue
		}
		// a name that means no rule after the move is a stale row, which check says
		if len(project.RulesNamed(now.book().Rules, n.name)) == 0 {
			continue
		}
		if _, was, is, rebound := project.Rebound(old.book().Rules, now.book().Rules, stays, sameAcross(old, now), []project.NamingLine{{Name: n.name}}); rebound {
			return refusedUpgrade(advise("take it out, run gragas upgrade again, and write it anew for the rule meant"),
				"%s names %s, %s", n.where, w.r.said.say(n.name), w.r.said.say(fmt.Sprintf("which means %s and would mean %s: a move never changes what a line names", project.SaidRules(was), project.SaidRules(is))))
		}
	}
	return nil
}
