package coreapi

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// recordedRule is a rule in play that a recorded run shows, by the judge its binding names.
type recordedRule struct {
	id, judge   string
	must, trial bool
	point       model.RunPoint
}

// recordedRules is every such rule of the book, in its order. A rule on trial is no must here.
func recordedRules(book model.Book, seat func(string) project.Seat) []recordedRule {
	var out []recordedRule
	for _, r := range book.Rules {
		if at := seat(string(r.ID)); at.Outside || at.Gone != "" {
			continue
		}
		for _, b := range r.Bindings {
			if !recordedBinding(b) {
				continue
			}
			judge, named := b.Value.(string)
			if !named {
				judge = "" // no judge has that name, so the rule is not checked
			}
			trial := r.Status != model.Active
			out = append(out, recordedRule{string(r.ID), judge, !trial && r.Strength == model.Must, trial, b.RunPoint})
		}
	}
	return out
}

// recordedBinding is whether b is in force and says that a recorded run shows its rule.
func recordedBinding(b model.Binding) bool {
	return proof.IsRecorded(b) && b.Severity != model.SeverityOff
}

// recordedCheck holds a project's recorded runs to its rules. Every word of a run, or of the project's file, is said
// through its names list and quoted.
type recordedCheck struct {
	at    recordedAt
	ask   ProjectAsk
	names *format.Names
	runs  []proof.OpenedRun
	rows  []model.HeldCheck
	rules []recordedRule
	// file is the checks file and folder the runs' own, each from the repository's root.
	file, folder string
	// unread is why no run of the project was judged, empty where they were.
	unread string
	// waived is the waiver that stands for a rule at the checks file, and whether there is one.
	waived func(rule string) (string, bool)
	// taken is how a row of a rule that reads it no more is mended. It names the waiver where what the merge base asked
	// is still compared: in a rulebook that is a folder of the repository, and for a rule that took another's place. No
	// rule named is one no recorded run shows.
	taken func(rule string) string
	out   model.ProjectCheck
	// partly are the rules a judge could not compare all of.
	partly []string
}

// recordedChecks adds to a check what the project's recorded runs show. Git is asked only where a run is there. A run
// that is there and refused is a finding whether or not the project asks for it. The second answer is the rules a judge
// could not compare all of.
func recordedChecks(ctx context.Context, tree port.Tree, l project.Loaded, ask ProjectAsk, book recordedBook, out model.ProjectCheck) (model.ProjectCheck, []string) {
	c := recordedCheck{ask: ask, names: book.names, file: checksFile(l, ask), folder: runsOf(l.Folder), out: out}
	c.waived = func(rule string) (string, bool) { return checksWaiver(l, ask, rule) }
	c.taken = func(rule string) string {
		mend := " in " + c.word(c.file)
		if released(l) && (rule == "" || !slices.ContainsFunc(book.book.Rules, func(r model.Rule) bool { return string(r.ReplacedBy) == rule })) {
			return mend
		}
		return mend + ", and write a skip of the rule with in " + c.word(ask.Files.Checks) + ", until, reason and owner, where the merge base asks for it"
	}
	c.rules = recordedRules(book.book, book.seat)
	if l.Records.Checks != nil {
		c.rows = l.Records.Checks.Checks
	}
	c.open(ctx, tree, l)
	c.unshown(book.seat)
	for _, r := range c.rules {
		c.rule(ctx, r)
	}
	c.unflagged()
	return c.out, c.partly
}

// recordedBook is what the recorded runs ask of the rules and the names list.
type recordedBook struct {
	book  model.Book
	seat  func(string) project.Seat
	names *format.Names
}

// open reads the runs and what they are held to, and refuses each that is no run of this project.
func (c *recordedCheck) open(ctx context.Context, tree port.Tree, l project.Loaded) {
	root, err := tree.OpenIn(l.Root, l.Folder)
	if err == nil {
		c.runs, err = proof.OpenRecordedRuns(tree, root)
	}
	if err != nil {
		c.unread = "the recorded runs were not read"
		c.refuseRun("", c.whyOf(err)+"; no recorded run was read", recordedAgain)
		return
	}
	if len(c.runs) == 0 {
		return
	}
	for _, r := range c.runs {
		if r.Err != nil {
			c.refuseRun(r.Name, c.whyOf(r.Err), mendOfRun(r.Err))
		} else if !slices.ContainsFunc(c.rows, func(h model.HeldCheck) bool { return madeBy(r, h) }) {
			c.refuseRun(r.Name, "no row of "+c.word(c.file)+" names the command that made it", "take the run's folder out, or write its row")
		}
	}
	at, beside, err := readRecordedAt(ctx, l, c.ask)
	switch {
	case err != nil:
		c.unread = "git gave no answer, so no recorded run was judged: " + c.text(err.Error())
	case beside.why != "":
		c.unread = "the recorded runs were refused"
		c.refuseRun("", beside.why, beside.fix)
	}
	c.at = at
}

// madeBy is whether the run was made by the row's own command.
func madeBy(r proof.OpenedRun, h model.HeldCheck) bool {
	words, plain := project.RecordedWords(h.Command)
	return plain && r.Err == nil && r.Run.By(words)
}

// unshown refuses a row that asks for the run of a rule in play that no recorded run shows.
func (c *recordedCheck) unshown(seat func(string) project.Seat) {
	for _, h := range c.rows {
		at := seat(h.Rule)
		if h.Recorded == nil || at.Outside || at.Gone != "" ||
			slices.ContainsFunc(c.rules, func(r recordedRule) bool { return r.id == h.Rule }) {
			continue
		}
		c.refuseRow(h.Rule, "no recorded run shows this rule: take recorded out of its row"+c.taken(""))
	}
}

// rule holds one rule to every row the project has for it.
func (c *recordedCheck) rule(ctx context.Context, r recordedRule) {
	uses, known := proof.RecordedUses(r.judge)
	rows := 0
	for _, h := range c.rows {
		if h.Rule != r.id {
			continue
		}
		rows++
		runs := slices.DeleteFunc(slices.Clone(c.runs), func(o proof.OpenedRun) bool { return !madeBy(o, h) })
		switch extra := unusedNames(h.Recorded, uses); {
		case !known:
			c.notChecked(r, h, "", []string{"this gragas has no judge " + c.word(r.judge) + "; a newer gragas may have it"}, nil)
		case len(extra) > 0:
			c.refuseRow(r.id, "recorded."+extra[0]+" is not read for this rule: take it out of its row"+c.taken(r.id))
		case c.unread != "":
			c.notChecked(r, h, "", []string{c.unread}, nil)
		case len(runs) == 0:
			c.notChecked(r, h, "", []string{"no record"}, nil)
		default:
			c.held(ctx, r, h, runs)
		}
	}
	if rows == 0 {
		c.notChecked(r, model.HeldCheck{}, "", []string{"no record, and no row of " + c.word(c.file) + " names the rule"}, nil)
	}
}

// held judges every run of one row, and names each engine of the row that none of them shows.
func (c *recordedCheck) held(ctx context.Context, r recordedRule, h model.HeldCheck, runs []proof.OpenedRun) {
	facts, err := c.at.facts(ctx, r.judge, h.Recorded)
	if err != nil {
		if at, ok := errors.AsType[*notCited](err); ok {
			c.refuseRow(r.id, c.word(at.path)+", which its row in "+c.word(c.file)+" names, "+at.why)
			return
		}
		c.notChecked(r, h, "", []string{"git gave no answer: " + c.text(err.Error())}, nil)
		return
	}
	words, _ := project.RecordedWords(h.Command)
	beside := c.at.head.Changes + untrackedBeside(c.at.head, c.folder)
	shown := map[string]bool{}
	for _, run := range runs {
		v := proof.HoldRecorded(run, proof.RecordedAsk{
			Judge: r.judge, Words: words, Commit: c.at.head.Commit, Tree: c.at.head.Tree, Beside: &beside, InTree: c.at.inTree, Facts: facts,
		})
		c.say(r, h, run.Name, v)
		// a run that shows a fault of an engine ran on it all the same
		if v.Answer != proof.RecordNothingFound && v.Answer != proof.RecordFinding {
			continue
		}
		for _, it := range run.Record.Items {
			if it.Name == "engine" {
				shown[it.Values.Text("engine")] = true
			}
		}
	}
	for _, engine := range canon.SortedKeys(facts.Floors) {
		if !shown[engine] {
			c.notChecked(r, h, "", []string{"no run shows the engine " + c.word(engine)}, nil)
		}
	}
}

// unusedNames is each name the row gives that its rule's judge does not read.
func unusedNames(r *model.HeldRecorded, uses []string) []string {
	if r == nil {
		return nil
	}
	var out []string
	for _, n := range []struct {
		name string
		said bool
	}{
		{"design", r.Design != ""}, {"floors", len(r.Floors) > 0}, {"migrations", len(r.Migrations) > 0},
		{"minimums", len(r.Minimums) > 0}, {"queries", len(r.Queries) > 0}, {"workload", r.Workload != ""},
	} {
		if n.said && !slices.Contains(uses, n.name) {
			out = append(out, n.name)
		}
	}
	return out
}
