package coreapi

import (
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// recordedParts is how many things of one run a finding says, and recordedWord how many bytes of one word of it.
const (
	recordedParts = 8
	recordedWord  = 120
)

const (
	recordedAgain = "make the run again on a clean checkout of HEAD, with the command the project's row names"
	recordedRow   = "write the row as the rule's page has it"
)

// checksFile is the project's checks file from the repository's root.
func checksFile(l project.Loaded, ask ProjectAsk) string {
	return path.Join(l.Folder, ask.Files.Checks)
}

// text is words that may hold the project's own, without its logins and listed names, on one line.
func (c *recordedCheck) text(s string) string { return heldShown(c.names, s) }

// word is one word out of a run or of the project's file, masked whole before it is cut, and quoted.
func (c *recordedCheck) word(s string) string {
	said := textSaid(c.names, s)
	if len(said) > recordedWord {
		cut := recordedWord
		for cut > 0 && !utf8.RuneStart(said[cut]) {
			cut--
		}
		said = said[:cut] + "..."
	}
	return strconv.Quote(said)
}

// whyOf is why a run, or the folder of them, was not read. A name a run gives is quoted, as any other word of it.
func (c *recordedCheck) whyOf(err error) string {
	r, ok := errors.AsType[*proof.RecordRefusal](err)
	if !ok {
		return c.text(err.Error())
	}
	why := c.text(r.Error())
	if strings.Contains(r.Why, "with the runs read before it") {
		why += "; a refused run takes its share too, so look at the refused runs first, then take out old ones"
	}
	if r.Output == "" {
		return why
	}
	return c.word(r.Output) + ": " + why
}

// reached is whether the run point this check was told is at or past the one a rule is held from. A check told none,
// as at a desk, reaches none.
func (c *recordedCheck) reached(from model.RunPoint) bool {
	at, need := slices.Index(model.RunPoints(), c.ask.RunPoint), slices.Index(model.RunPoints(), from)
	return at >= 0 && need >= 0 && at >= need
}

// find adds a finding of a rule from its run point on, and the same words as a line before it.
func (c *recordedCheck) find(kind model.GateKind, red bool, rule, file, msg, fix string) {
	if !red {
		c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: msg})
		return
	}
	of := rule
	if of == "" {
		of = file
	}
	c.out.Findings = append(c.out.Findings, gateFinding(kind, of, file, 0, msg, fix))
}

// refuseRow refuses what the project's own row says. It is so at every run point, since no run is asked.
func (c *recordedCheck) refuseRow(rule, why string) { c.refuseHeld(rule, true, why, recordedRow) }

// refuseHeld refuses what no run of a rule can be held to, whatever the run point, and says what mends it. It is a line
// where red is false.
func (c *recordedCheck) refuseHeld(rule string, red bool, why, fix string) {
	c.find(model.GateRecordedRunRefused, red, rule, c.file, rule+": "+why, fix)
	c.out.Recorded = append(c.out.Recorded, model.RecordedRow{Rule: rule, Asked: true, State: model.RecordedIsRefused, Why: []string{why}})
}

// mendOfRun is what mends a run that was refused. Where its format is refused, the same command would write the same
// file, so the form to write is named.
func mendOfRun(err error) string {
	if r, ok := errors.AsType[*proof.RecordRefusal](err); ok && r.At == "format" {
		return `have the command write "format": ` + strconv.Itoa(proof.RecordedRunFormat) + ` in run.json (gragas's ` +
			`docs/checks.md has the form), take the run's folder out, and make the run again on a clean checkout of HEAD`
	}
	return recordedAgain
}

// refuseRun refuses a run no rule was held to, or all of them where name is empty, and says what mends it. It is a line
// where every rule that a recorded run shows is on trial, and ends the check only where one of them is a must rule:
// nobody can say which rule the run was made for. No waiver stands for it.
func (c *recordedCheck) refuseRun(name, why, fix string) {
	msg := "the recorded runs are refused: " + why
	if name != "" {
		msg = "the recorded run " + c.word(name) + " is refused: " + why
	}
	red := slices.ContainsFunc(c.rules, func(r recordedRule) bool { return !r.trial && c.reached(r.point) })
	c.find(model.GateRecordedRunRefused, red, "", strings.TrimSuffix(c.folder, "/"), msg, fix)
	if red && !slices.ContainsFunc(c.rules, func(r recordedRule) bool { return r.must && c.reached(r.point) }) {
		c.out.Findings[len(c.out.Findings)-1].Advisory = true
	}
}

// soften takes each finding of one rule's run, from at on, out of what ends the check: where a waiver of that rule
// stands at the checks file it becomes a line, and where the rule is no must it stays listed.
func (c *recordedCheck) soften(r recordedRule, at int) {
	if _, waived := c.waived(r.id); waived {
		for _, f := range c.out.Findings[at:] {
			c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: f.Msg + "; a waiver stands for it"})
		}
		c.out.Findings = c.out.Findings[:at]
		return
	}
	for i := at; i < len(c.out.Findings); i++ {
		c.out.Findings[i].Advisory = !r.must
	}
}

// notChecked says that no run shows a rule. It is a finding where the project asks for the run of a must rule.
func (c *recordedCheck) notChecked(r recordedRule, h model.HeldCheck, run string, why, own []string) {
	asked := h.Recorded != nil
	msg := r.id + " is not checked: " + strings.Join(why, "; ")
	red := asked && r.must && c.reached(r.point)
	if _, waived := c.waived(r.id); red && waived {
		red, msg = false, msg+"; a waiver stands for it"
	}
	c.find(model.GateRecordedRunMissing, red, r.id, c.file, msg,
		"record what is missing with the command the row names, or write a waiver for the rule with the path "+c.word(c.ask.Files.Checks))
	c.out.Recorded = append(c.out.Recorded, model.RecordedRow{Rule: r.id, Run: run, Asked: asked, State: model.RecordedIsNotChecked, Why: why, Own: own})
}

// say says what one run shows of one rule. A rule on trial is said and never red.
func (c *recordedCheck) say(r recordedRule, h model.HeldCheck, run string, v proof.RecordVerdict) {
	name, bare := c.word(run), textSaid(c.names, run)
	why, own := c.parts(v.Parts), c.parts(v.Own)
	if v.Answer == proof.RecordNotChecked {
		c.notChecked(r, h, bare, append([]string{"run " + name}, why...), own)
		c.beside(v.Uncompared)
		return
	}
	row := model.RecordedRow{Rule: r.id, Run: bare, Asked: h.Recorded != nil, State: model.RecordedIsRefused, Why: why, Own: own}
	red := !r.trial && c.reached(r.point)
	file := c.text(c.folder + run)
	said, before := strings.Join(why, "; "), len(c.out.Findings)
	switch v.Answer {
	case proof.RecordNothingFound:
		row.State = model.RecordedIsShown
	case proof.RecordFinding:
		row.State = model.RecordedIsFault
		c.find(model.GateRecordedRunFault, red, r.id, file, r.id+": the recorded run "+name+" shows a fault: "+said,
			"mend what the run shows, and record it again")
	default:
		c.find(model.GateRecordedRunRefused, red, r.id, file, r.id+": the recorded run "+name+" is refused: "+said, recordedAgain)
	}
	c.soften(r, before)
	c.out.Recorded = append(c.out.Recorded, row)
	if len(v.Uncompared) > 0 {
		c.partly = append(c.partly, r.id)
	}
	c.beside(v.Uncompared)
}

// beside says what a judge could not compare. It is no finding.
func (c *recordedCheck) beside(parts []proof.RecordPart) {
	for _, said := range c.parts(parts) {
		c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: said})
	}
}

// parts is what a judge has to say, the gravest first, and how many more there are. The judge's own words hold none of
// the run's, and each text of the run beside them is masked and quoted.
func (c *recordedCheck) parts(all []proof.RecordPart) []string {
	sorted := slices.Clone(all)
	slices.SortStableFunc(sorted, func(a, b proof.RecordPart) int { return int(b.Answer) - int(a.Answer) })
	var out []string
	for i, p := range sorted {
		if i == recordedParts {
			return append(out, "and "+strconv.Itoa(len(sorted)-i)+" more")
		}
		out = append(out, c.part(p))
	}
	return out
}

func (c *recordedCheck) part(p proof.RecordPart) string {
	var b strings.Builder
	if p.Item != "" {
		b.WriteString(p.Item)
		if p.Line > 0 {
			b.WriteString(" (line " + strconv.Itoa(p.Line) + ")")
		}
		b.WriteString(": ")
	}
	b.WriteString(p.Why)
	if p.Count > 0 {
		b.WriteString(", " + strconv.FormatInt(p.Count, 10))
	}
	for _, l := range p.Labels {
		b.WriteString(", " + l.Key + " " + c.word(l.Text))
	}
	return b.String()
}

// unflagged says that this check was told no run point, where the project asks for a run: none of it is red then.
func (c *recordedCheck) unflagged() {
	if c.ask.RunPoint != "" || !slices.ContainsFunc(c.out.Recorded, func(r model.RecordedRow) bool { return r.Asked }) {
		return
	}
	c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{
		Msg: "the project asks for recorded runs, and this check was told no run point, so none of them is asked for here: the CI line names it with --run-point",
	})
}
