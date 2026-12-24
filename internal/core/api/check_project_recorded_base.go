package coreapi

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// recordedBaseChecks adds to out each row of the checks file that asks less of its recorded run than it did at the merge
// base. A waiver for the rule at the checks file makes it a line. A row of a retired rule is compared with those of the
// rule in force that took its place, and one whose rule nothing in force took the place of is always a line. So is one
// whose successor no recorded run shows, where the release says so (released). In a release, the
// finding of a rule that is no must is listed and ends nothing. In a rulebook that is a folder of the repository it ends
// the check for any rule, since one change there can lower the rule and drop its run.
func recordedBaseChecks(l project.Loaded, was, now []model.HeldCheck, rules baseRules, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	c := recordedCheck{names: rules.names, file: path.Join(l.Folder, ask.Files.Checks), out: out}
	asked, before := c.stillAsked(l, was, rules)
	for _, w := range project.WeakerRecorded(asked, now) {
		rule := c.text(w.Rule)
		msg := rule + " asks less of its recorded run than at the merge base: "
		if old, ok := before[askedRow{w.Rule, w.Command}]; ok {
			msg = rule + ", which took the place of " + c.text(old) + ", asks less of its recorded run than that did at the merge base: "
		}
		var less []string
		if w.Now != "" {
			less = append(less, "the command was "+c.word(w.Command)+" and is "+c.word(w.Now))
		}
		for _, lost := range w.Lost {
			less = append(less, c.text(lost))
		}
		msg += strings.Join(less, "; ")
		if _, stands := checksWaiver(l, ask, w.Rule); stands {
			c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: msg + "; a waiver stands for it"})
			continue
		}
		f := gateFinding(model.GateRecordedAskWeakened, rule, c.file, 0, msg,
			"write it back in "+c.file+", or keep a row of the rule there and write a waiver for the rule with the path "+ask.Files.Checks)
		f.Advisory = released(l) && !mustRule(rules.book, w.Rule)
		c.out.Findings = append(c.out.Findings, f)
	}
	return c.out
}

// withoutTheRun is how a project goes on without the recorded run a row of its checks file asked for, empty for a row
// that asked for none. No waiver stands for a row that is gone.
func withoutTheRun(was []model.HeldCheck, rule, checks string) string {
	if !slices.ContainsFunc(was, func(w model.HeldCheck) bool { return w.Rule == rule && w.Recorded != nil }) {
		return ""
	}
	return "; to go on without its recorded run, keep the row, take recorded out of it and write a waiver for the rule with the path " + checks
}

// askedRow is a row by its rule and its command.
type askedRow struct{ rule, command string }

// stillAsked is the rows of the merge base whose rule is held here now, a retired rule's under the one that took its
// place, and the rule each of those had. Every other row that asked for a run is a line of its own.
func (c *recordedCheck) stillAsked(l project.Loaded, was []model.HeldCheck, rules baseRules) (asked []model.HeldCheck, before map[askedRow]string) {
	before = map[askedRow]string{}
	for _, w := range was {
		rule := heldNow(w.Rule, rules)
		if rule == "" {
			if w.Recorded != nil {
				c.noLongerAsked(l, w.Rule, rules)
			}
			continue
		}
		if rule != w.Rule && w.Recorded != nil && released(l) && !shownByRun(rule, rules) {
			c.lineOnce("the recorded run of " + c.text(w.Rule) + " is no longer asked: " + c.text(rule) + " took its place, and no recorded run shows that rule in this release")
			continue
		}
		if rule != w.Rule {
			before[askedRow{rule, w.Command}] = w.Rule
			w.Rule = rule
			asked = append(asked, w)
			continue
		}
		if read, held := c.stillRead(l, w, rules); held {
			asked = append(asked, read)
		}
	}
	return asked, before
}

// released is whether the pin names a release and the rulebook read is the one it names, byte for byte. A rulebook that
// is a folder of the repository is not: a change of the project's own can take a binding out of it.
func released(l project.Loaded) bool {
	return l.Pin.Version != "" && l.Pin.ContentHash != "" && l.Sum.Fingerprint == l.Pin.ContentHash
}

// shownByRun is whether a binding in force says that a recorded run shows the rule, by a judge there is or by another.
func shownByRun(id string, rules baseRules) bool {
	return slices.ContainsFunc(rules.book.Rules, func(r model.Rule) bool {
		return string(r.ID) == id && slices.ContainsFunc(r.Bindings, recordedBinding)
	})
}

// heldNow is the rule itself where it is held here, else the first one held here that took its place, and empty where
// there is none.
func heldNow(id string, rules baseRules) string {
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		if s := rules.seat(id); s.Gone == "" && !s.Outside {
			return id
		}
		seen[id] = true
		i := slices.IndexFunc(rules.book.Rules, func(r model.Rule) bool { return string(r.ID) == id })
		if i < 0 {
			return ""
		}
		id = string(rules.book.Rules[i].ReplacedBy)
	}
	return ""
}

// noLongerAsked says once why a rule's recorded run is not asked for any more.
func (c *recordedCheck) noLongerAsked(l project.Loaded, id string, rules baseRules) {
	why := "the rule is not in play here"
	part, _, _ := strings.Cut(id, ".")
	switch {
	case !slices.Contains(l.Pin.Parts(), part):
		why = "the project no longer takes " + c.text(part)
	case slices.ContainsFunc(rules.book.Rules, func(r model.Rule) bool { return string(r.ID) == id && r.Status == model.Retired }):
		why = "the rulebook the pin names has retired " + c.text(id)
	case rules.seat(id).Gone != "":
		why = "the rulebook the pin names does not hold " + c.text(id)
	}
	c.lineOnce("the recorded run of " + c.text(id) + " is no longer asked: " + why)
}

// lineOnce adds a line that is not there yet.
func (c *recordedCheck) lineOnce(msg string) {
	line := model.NotChecked{Msg: msg}
	if !slices.Contains(c.out.NotChecked, line) {
		c.out.NotChecked = append(c.out.NotChecked, line)
	}
}

// checksWaiver is the active waiver of the project that stands for the rule at its checks file, and whether there is one.
// One whose expiry is past, or cannot be told since no date was given, stands for nothing.
func checksWaiver(l project.Loaded, ask ProjectAsk, rule string) (string, bool) {
	today := dateOf(ask.Today)
	i := slices.IndexFunc(l.Records.Waivers.Waivers, func(w model.Waiver) bool {
		return w.State == model.WaiverActive && w.Rule == rule && w.Path == ask.Files.Checks && w.Expiry >= today
	})
	if today == "" || i < 0 {
		return "", false
	}
	return l.Records.Waivers.Waivers[i].ID, true
}

// mustRule is whether the book holds the rule as a must rule in force. No finding about another one ends a check.
func mustRule(book model.Book, id string) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool {
		return string(r.ID) == id && r.Strength == model.Must && r.Status == model.Active
	})
}
