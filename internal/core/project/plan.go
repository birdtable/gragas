package project

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// PlanSetting is one setting of a tool that a rule has otherwise after the
// change than before it.
type PlanSetting struct {
	Rule                     model.RuleID
	Tool, Key, Before, After string
}

// PlanOwn is a line of the project's own linter files about a rule, as it
// stands to the release after the change: Word is OwnWeaker or OwnUnjudged.
type PlanOwn struct {
	Rule model.RuleID
	File string
	Line int
	Word model.OwnWord
}

// PlanScope is a rule the change gives another scope or other exemptions, in
// words.
type PlanScope struct {
	Rule          model.RuleID
	Before, After string
}

// PlanInput is what a plan's headings are made from: how each rule stands
// before and after the change, the settings and the scopes that differ, the
// rules that begin and cease to apply in the project, and the project's own
// lines. Every word is the true one.
type PlanInput struct {
	Was, Now       map[model.RuleID]model.RuleStanding
	Settings       []PlanSetting
	Scopes         []PlanScope
	Begins, Ceases []model.RuleID
	Own            []PlanOwn
	// Say shows a word on a screen.
	Say func(string) string
}

// planHeading is one of the headings of a plan's rules. A rule stands under
// one of them.
type planHeading int

const (
	planAdd planHeading = iota
	planDrop
	planTighten
	planLoosen
	planChanged
	planNone
)

// planHeadings are the headings in their order, each with what became of a rule
// under it.
func planHeadings() [planNone]struct{ title, became string } {
	return [planNone]struct{ title, became string }{
		planAdd:     {"Add", "the rule is added"},
		planDrop:    {"Drop", "the rule is dropped"},
		planTighten: {"Tighten", "the rule is tightened"},
		planLoosen:  {"Loosen", "the rule is loosened"},
		planChanged: {"Changed", "the rule is changed"},
	}
}

// notRanked is said once above the rules under Changed.
const notRanked = "gragas doesn't know which way is stricter"

// planRow is what differs of one rule: the parts of its line, the changes the
// document holds, and which ways it moves.
type planRow struct {
	id                       model.RuleID
	heading                  planHeading
	standing                 model.RuleStanding // after the change, before it for a gone rule
	said                     []Said
	changes                  []model.Change
	decisions                []Said
	looser, tighter, unknown bool
}

// RulePlan is what stands otherwise after a change: a section for each heading,
// always all five, one on the decisions it touches, one that counts the new
// rules of subjects the pin does not take, and the same changes for the
// document. Each section holds the true words, and its shown form the ones Say
// makes of them.
func RulePlan(in PlanInput) (model.Delta, []model.Section) {
	var delta model.Delta
	var rows []planRow
	notTaken := 0
	for _, id := range in.ids() {
		if _, had := in.Was[id]; !had && in.Now[id].Taken == model.TakenNot {
			notTaken++
			continue
		}
		if row := in.row(id); row.heading != planNone {
			rows = append(rows, row)
			delta.Changes = append(delta.Changes, row.changes...)
		}
	}
	out := planSections(rows, notTaken, asHeld)
	for i, shown := range planSections(rows, notTaken, in.Say) {
		out[i].Shown = &shown
	}
	return delta, out
}

// ids are the rules of before and after, each once, in order.
func (in PlanInput) ids() []model.RuleID {
	out := make([]model.RuleID, 0, len(in.Now))
	for id := range in.Now {
		out = append(out, id)
	}
	for id := range in.Was {
		if _, here := in.Now[id]; !here {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// planSections are the sections of rows with each word as say has it.
func planSections(rows []planRow, notTaken int, say func(string) string) []model.Section {
	var out []model.Section
	var decisions []string
	for i, h := range planHeadings() {
		var lines []string
		for _, r := range rows {
			if r.heading == planHeading(i) {
				lines = append(lines, r.line(say))
			}
		}
		title := h.title + " (" + strconv.Itoa(len(lines)) + ")"
		if planHeading(i) == planChanged && len(lines) > 0 {
			lines = append([]string{notRanked}, lines...)
		}
		out = append(out, model.Section{Title: title, Lines: lines})
	}
	for _, r := range rows {
		for _, d := range r.decisions {
			decisions = append(decisions, d(say))
		}
	}
	if len(decisions) > 0 {
		out = append(out, model.Section{Title: "Your decisions it touches", Lines: decisions})
	}
	if notTaken > 0 {
		out = append(out, model.Section{Title: "Not taken", Lines: []string{model.Plural(notTaken, "new rule") + " in subjects the pin does not take"}})
	}
	return out
}

// line is r's rule and what differs of it.
func (r planRow) line(say func(string) string) string {
	parts := make([]string, len(r.said))
	for i, said := range r.said {
		parts[i] = said(say)
	}
	return fmt.Sprintf("%s (%s, %s): %s", say(string(r.id)), r.standing.Strength, r.standing.Status, strings.Join(parts, "; "))
}

// row is how the rule id moves. A rule that is new or gone, or whose subject is
// taken or given up, is added or dropped; else what is known to be looser comes
// before what is tighter, and that before what can't be ranked.
func (in PlanInput) row(id model.RuleID) planRow {
	was, had := in.Was[id]
	now, has := in.Now[id]
	r := planRow{id: id, heading: planNone, standing: now}
	held, holds := had && was.Taken != model.TakenNot, has && now.Taken != model.TakenNot
	switch {
	case !held && !holds:
		return r
	case !held:
		r.heading = planAdd
		what := "new"
		if now.Taken == model.TakenLeftOut {
			what = "new, left out"
		}
		r.tell("taken", was.Taken, now.Taken, what)
	case !holds:
		r.heading = planDrop
		what := "not taken"
		if !has {
			what, r.standing = "gone", was
		}
		r.tell("taken", was.Taken, now.Taken, what)
	default:
		r.compare(was, now)
		if was.Taken == model.TakenYes || now.Taken == model.TakenYes {
			r.applies(in)
		}
		if was.Taken == model.TakenYes && now.Taken == model.TakenYes {
			r.settings(in.Settings)
		}
		r.rank()
	}
	if r.heading != planNone {
		r.touches(was, now, in.Own)
	}
	return r
}

// tell adds a change of field, and what the row says of it.
func (r *planRow) tell(field, before, after, what string) {
	r.said = append(r.said, func(func(string) string) string { return what })
	r.change(field, before, after)
}

func (r *planRow) change(field, before, after string) {
	r.changes = append(r.changes, model.Change{Entity: "rule:" + string(r.id), Field: field, Before: before, After: after})
}

// rank gives r its heading by the ways it moves.
func (r *planRow) rank() {
	switch {
	case r.looser:
		r.heading = planLoosen
	case r.tighter:
		r.heading = planTighten
	case r.unknown:
		r.heading = planChanged
	}
}

// compare takes what differs of a rule the project holds, or leaves out, before
// and after.
func (r *planRow) compare(was, now model.RuleStanding) {
	left := was.Taken == model.TakenLeftOut
	switch {
	case was.Taken == now.Taken:
	case left:
		r.tighter = true
		r.tell("taken", was.Taken, now.Taken, "left out, now taken")
	default:
		r.looser = true
		r.tell("taken", was.Taken, now.Taken, "now left out")
	}
	// what is left out before and after holds nothing that can move
	idle := left && now.Taken == model.TakenLeftOut
	r.step("strength", idle, string(was.Strength), string(now.Strength), string(model.May), string(model.Should), string(model.Must))
	r.step("status", idle, string(was.Status), string(now.Status), string(model.Trial), string(model.Active))
	r.skips(was, now)
}

// applies takes whether r's rule begins or ceases to apply in the project, which
// is known to be stricter or looser, and that its scope differs, which is not.
func (r *planRow) applies(in PlanInput) {
	switch {
	case slices.Contains(in.Ceases, r.id):
		r.looser = true
		r.tell("applies", "yes", "no", "no longer applies here")
	case slices.Contains(in.Begins, r.id):
		r.tighter = true
		r.tell("applies", "no", "yes", "now applies here")
	}
	for _, s := range in.Scopes {
		if s.Rule == r.id {
			r.unknown = true
			r.tell("scope", s.Before, s.After, "where it applies has changed")
		}
	}
}

// step takes field, whose words are given with the stricter later. Where the
// rule is idle its change is of no known way.
func (r *planRow) step(field string, idle bool, was, now string, words ...string) {
	if was == now {
		return
	}
	r.tell(field, was, now, was+", now "+now)
	before, after := slices.Index(words, was), slices.Index(words, now)
	switch {
	case idle:
		r.unknown = true
	case after > before:
		r.tighter = true
	default:
		r.looser = true
	}
}

// settings takes the settings of r's rule that differ.
func (r *planRow) settings(all []PlanSetting) {
	for _, s := range all {
		if s.Rule != r.id {
			continue
		}
		r.unknown = true
		r.said = append(r.said, func(say func(string) string) string {
			return say(s.Tool) + " " + say(s.Key) + ": " + say(s.Before) + ", now " + say(s.After)
		})
		r.change("setting", s.Tool+" "+s.Key+": "+s.Before, s.Tool+" "+s.Key+": "+s.After)
	}
}

// skips takes the pin's lines about r's rule that differ, each by its folder: a
// skip put in loosens and one taken away tightens.
func (r *planRow) skips(was, now model.RuleStanding) {
	gone, came := without(was.Differences, now.Differences), without(now.Differences, was.Differences)
	gone, came = r.changed(gone, false), r.changed(came, true)
	for _, d := range came {
		at := slices.IndexFunc(gone, func(g model.RuleDifference) bool { return g.Path == d.Path })
		if at < 0 {
			r.skip(d.Path, "", skipLasts(d), "put in "+skipLasts(d))
			r.looser = true
			continue
		}
		old := gone[at]
		gone = slices.Delete(gone, at, at+1)
		if old.Until == d.Until {
			// its reason, its owner or who approved it
			r.skip(d.Path, skipLasts(old), skipLasts(d), "in other words")
			r.unknown = true
			continue
		}
		r.skip(d.Path, skipLasts(old), skipLasts(d), skipLasts(old)+", now "+skipLasts(d))
		// a skip with no last day lasts longest
		longer := d.Until == "" || old.Until != "" && d.Until > old.Until
		r.looser, r.tighter = r.looser || longer, r.tighter || !longer
	}
	for _, d := range gone {
		r.skip(d.Path, skipLasts(d), "", "taken away")
		r.tighter = true
	}
}

// changed says the lines of change among lines, put in or taken away, and
// gives back the rest. Which value is stricter only a plugin knows, so the row
// is neither looser nor tighter.
func (r *planRow) changed(lines []model.RuleDifference, put bool) []model.RuleDifference {
	return slices.DeleteFunc(lines, func(d model.RuleDifference) bool {
		if d.Kind != model.DiffChanged {
			return false
		}
		before, after, what := d.Value, "", "taken away"
		if put {
			before, after, what = "", d.Value, "put in"
		}
		r.said = append(r.said, func(say func(string) string) string { return d.Masked(say).ChangeSaid() + ": " + what })
		r.change("change", before, after)
		r.unknown = true
		return true
	})
}

// skip says one line of the pin at a folder.
func (r *planRow) skip(folder, before, after, what string) {
	r.said = append(r.said, func(say func(string) string) string { return "skip " + skipPlace(folder, say) + " " + what })
	r.change("skip", before, after)
}

// skipLasts is how long the skip d lasts.
func skipLasts(d model.RuleDifference) string {
	if d.Until == "" {
		return "for good"
	}
	return "until " + d.Until
}

// skipPlace is where a skip is.
func skipPlace(folder string, say func(string) string) string {
	if folder == "." {
		return "for the whole project"
	}
	return "in " + SaidBy("/", folder, say)
}

// without is a without each of b, one for one.
func without(a, b []model.RuleDifference) []model.RuleDifference {
	out := slices.Clone(a)
	for _, d := range b {
		if at := slices.Index(out, d); at >= 0 {
			out = slices.Delete(out, at, at+1)
		}
	}
	return out
}

// touches takes the decisions of the project about r's rule: the skips that
// stand through the change, and its own lines that are weaker than the release,
// or can't be told to be.
func (r *planRow) touches(was, now model.RuleStanding, own []PlanOwn) {
	became := planHeadings()[r.heading].became
	stay := without(now.Differences, without(now.Differences, was.Differences))
	switch {
	case r.heading == planAdd:
		stay = now.Differences
	case now.Taken == "":
		// the release has the rule no more, and the pin still names it
		stay = was.Differences
	}
	for _, d := range stay {
		r.decisions = append(r.decisions, func(say func(string) string) string {
			if d.Kind == model.DiffChanged {
				return "change of " + say(string(r.id)) + ", " + d.Masked(say).ChangeSaid() + ": " + became
			}
			return "skip of " + say(string(r.id)) + " " + skipPlace(d.Path, say) + ", " + skipLasts(d) + ": " + became
		})
	}
	if r.heading == planDrop {
		return
	}
	for _, o := range own {
		if o.Rule != r.id {
			continue
		}
		r.decisions = append(r.decisions, func(say func(string) string) string {
			at := SaidBy("/", o.File, say)
			if o.Line > 0 {
				at += ":" + strconv.Itoa(o.Line)
			}
			effect := "gragas can't tell its effect"
			if o.Word == model.OwnWeaker {
				effect = "it is weaker than the release"
			}
			return "your own line " + at + " on " + say(string(r.id)) + ": " + became + ", and " + effect
		})
	}
}
