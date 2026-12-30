package coreapi

import (
	"context"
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
	at recordedAt
	// files is HEAD's tree, for what a row asks.
	files rowFiles
	ask   ProjectAsk
	names *format.Names
	runs  []proof.OpenedRun
	rows  []model.HeldCheck
	rules []recordedRule
	// systems is what a judge of a run's steps is given.
	systems *proof.RunSystems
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
func recordedChecks(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book recordedBook, out model.ProjectCheck) (model.ProjectCheck, []string) {
	c := recordedCheck{ask: ask, names: book.names, systems: book.systems, file: checksFile(l, ask), folder: runsOf(l.Folder), out: out}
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
	c.open(ctx, p, l)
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
	// systems is nil where no rule of the book is judged by a run's steps.
	systems *proof.RunSystems
}

// open reads the runs and what they are held to, and refuses each that is no run of this project.
func (c *recordedCheck) open(ctx context.Context, p port.Ports, l project.Loaded) {
	root, err := p.Tree.OpenIn(l.Root, l.Folder)
	if err == nil {
		c.runs, err = proof.OpenRecordedRuns(p.Tree, root)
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
		} else if !slices.ContainsFunc(c.rows, func(h model.HeldCheck) bool { return c.fits(r, h) > proof.RunFitsNot }) {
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
	c.at, c.files = at, at.rowFiles(ctx, p.Dependencies, l)
}

// fitOf is how the run stands to the row, for a rule whose binding names judge.
func (c *recordedCheck) fitOf(r proof.OpenedRun, h model.HeldCheck, judge string) proof.RunFit {
	words, plain := project.RecordedWords(h.Command)
	if !plain || r.Err != nil {
		return proof.RunFitsNot
	}
	return proof.FitOf(judge, r.Run, words, c.systems)
}

// fits is the best a run stands to the row, over each judge of its rule. With none it is held to the command alone.
func (c *recordedCheck) fits(r proof.OpenedRun, h model.HeldCheck) proof.RunFit {
	best, judged := proof.RunFitsNot, false
	for _, rule := range c.rules {
		if rule.id == h.Rule {
			best, judged = max(best, c.fitOf(r, h, rule.judge)), true
		}
	}
	if !judged {
		return c.fitOf(r, h, "")
	}
	return best
}

// runsOf is the runs a row is held to: those that are its own, and those that hold a part of what its judge asks for
// and are no other row's own.
func (c *recordedCheck) runsOf(h model.HeldCheck, judge string) []proof.OpenedRun {
	var out []proof.OpenedRun
	for _, r := range c.runs {
		fit := c.fitOf(r, h, judge)
		if fit == proof.RunFitsWhole || fit == proof.RunFitsPart &&
			!slices.ContainsFunc(c.rows, func(o model.HeldCheck) bool { return c.fits(r, o) == proof.RunFitsWhole }) {
			out = append(out, r)
		}
	}
	return out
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
		runs := c.runsOf(h, r.judge)
		words, _ := project.RecordedWords(h.Command)
		shut := proof.StepsShut(r.judge, words)
		switch extra := unusedNames(h.Recorded, uses); {
		case !known:
			c.notChecked(r, h, "", []string{"this gragas has no judge " + c.word(r.judge) + "; a newer gragas may have it"}, nil)
		case len(extra) > 0:
			c.refuseHeld(r.id, !r.trial, "recorded."+extra[0]+" is not read for this rule: take it out of its row"+c.taken(r.id), recordedRow)
		case shut != "":
			c.notChecked(r, h, "", []string{shut}, nil)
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

// facts is what the project says for the rule's judge. Where the judge reads what git counts as changed, git is asked.
func (c *recordedCheck) facts(ctx context.Context, r recordedRule, h model.HeldCheck) (proof.RecordFacts, error) {
	var changed []string
	if r.judge == "selection" {
		var err error
		if changed, err = c.at.changed(ctx); err != nil {
			return proof.RecordFacts{}, err
		}
	}
	out, err := c.files.facts(r.judge, h.Recorded)
	out.Changed = changed
	return out, err
}

// held judges every run of one row, and names each engine of the row that none of them shows.
func (c *recordedCheck) held(ctx context.Context, r recordedRule, h model.HeldCheck, runs []proof.OpenedRun) {
	facts, err := c.facts(ctx, r, h)
	if err != nil {
		c.unfilled(r, h, err)
		return
	}
	facts.Systems = c.systems
	words, _ := project.RecordedWords(h.Command)
	beside := c.at.head.Changes + untrackedBeside(c.at.head, c.folder)
	shown := map[string]bool{}
	for _, run := range runs {
		if facts.Files, facts.TooLarge, err = c.named(run.Record); err != nil {
			c.notChecked(r, h, run.Name, []string{"git gave no answer: " + c.text(err.Error())}, nil)
			continue
		}
		v := proof.HoldRecorded(run, proof.RecordedAsk{
			Judge: r.judge, Words: words, Commit: c.at.head.Commit, Tree: c.at.head.Tree, Beside: &beside, InTree: c.at.inTree, Facts: facts,
			Today: dateOf(c.ask.Today),
		})
		c.say(r, h, run.Name, v)
		// a run that shows a fault of an engine ran on it all the same
		if v.Answer != proof.RecordNothingFound && v.Answer != proof.RecordFinding {
			continue
		}
		for _, engine := range run.Record.Engines(r.judge) {
			shown[engine] = true
		}
	}
	for _, engine := range canon.SortedKeys(facts.Floors) {
		if !shown[engine] {
			c.notChecked(r, h, "", []string{"no run shows the engine " + c.word(engine)}, nil)
		}
	}
}
