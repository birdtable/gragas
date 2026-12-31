package check

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

const (
	listFlag  = "list"
	sinceFlag = "since"
)

// listedLead is the list: a line a rule, and below it the project's own lines
// about it.
func listedLead(rules []model.ListedRule, ref model.ListedSince) []model.Block {
	since := ref.Ref
	if rules == nil {
		return []model.Block{model.Note{Text: "no list: not every tool could be asked"}}
	}
	items := make([]string, 0, len(rules))
	for _, r := range rules {
		state := stateSaid(r.State)
		if state == "" && r.Now != nil {
			state = takenSaid(r.Now.Taken)
			if r.Now.Taken == model.TakenYes {
				state = "taken, applies to no folder here"
			}
		}
		said := []string{fmt.Sprintf("%s (%s, %s%s): %s", r.Rule, r.Strength, r.Status, ownSaid(r), state)}
		if r.Partial {
			said[0] += " in part"
		}
		if r.Why != "" {
			said[0] += ", " + r.Why
		}
		if r.NoTool != "" {
			said = append(said, "no tool can judge it: "+r.NoTool)
		}
		for _, d := range r.Differences {
			said = append(said, differenceSaid(d))
		}
		if since != "" {
			said = append(said, wasSaid(r))
		}
		items = append(items, strings.Join(said, "; "))
	}
	if since == "" {
		return []model.Block{model.List{Items: items}}
	}
	// the two sides are read from files, so what only a tool's config says is not seen
	blind := model.Note{Text: "a change in a tool's own config alone is not in this list"}
	if len(items) == 0 {
		return unaskedSaid([]model.Block{model.Note{Text: "no rule stands otherwise than at " + since}, blind}, ref)
	}
	out := []model.Block{model.List{Items: items}, blind}
	return unaskedSaid(out, ref)
}

// unaskedSaid is out, and after it once that own lines are not listed where a
// tool could not be asked.
func unaskedSaid(out []model.Block, ref model.ListedSince) []model.Block {
	if ref.Unasked {
		out = append(out, model.Note{Text: "the project's own lines are not in this list: not every tool could be asked"})
	}
	return out
}

// stateSaid is a row's state in words.
func stateSaid(state model.RuleState) string {
	if state == model.StateUnknown {
		return "state not known"
	}
	return string(state)
}

// wasSaid is what stood at the ref and stands otherwise now.
func wasSaid(r model.ListedRule) string {
	was, now := r.Was, r.Now
	switch {
	case was == nil:
		return "new"
	case now == nil:
		return "was " + takenSaid(was.Taken)
	}
	var said []string
	if was.Taken != now.Taken {
		after := takenSaid(now.Taken)
		if now.Taken == model.TakenYes && r.State != "" && r.State != model.StateUnknown {
			after = string(r.State)
		}
		said = append(said, takenSaid(was.Taken)+", now "+after)
	}
	if was.Strength != now.Strength {
		said = append(said, fmt.Sprintf("%s, now %s", was.Strength, now.Strength))
	}
	if was.Status != now.Status {
		said = append(said, fmt.Sprintf("%s, now %s", was.Status, now.Status))
	}
	if !model.SameDifferences(was.Differences, now.Differences) {
		lines := make([]string, 0, len(was.Differences))
		for _, d := range was.Differences {
			lines = append(lines, differenceSaid(d))
		}
		if len(lines) == 0 {
			lines = []string{"no skip line"}
		}
		said = append(said, "was "+strings.Join(lines, " and "))
	}
	return strings.Join(said, "; ")
}

// differenceSaid is one line: of the project's own linter files its place,
// of the pin's skip lines where, until when, why and by whom.
func differenceSaid(d model.RuleDifference) string {
	if d.Kind == model.DiffOwnLine {
		return ownLineSaid(d)
	}
	if d.OfChange() {
		return d.ChangeSaid()
	}
	said := []string{"skipped in " + d.Path}
	if d.Package != "" {
		said = append(said, "by package "+d.Package)
	}
	if d.Lifted != "" {
		said = append(said, "and lifted in "+d.Lifted)
	}
	if d.Until != "" {
		said = append(said, "until "+d.Until)
	}
	if d.Reason != "" {
		said = append(said, "because "+d.Reason)
	}
	if d.Owner != "" {
		said = append(said, "by "+d.Owner)
	}
	if d.ApprovedBy != "" {
		said = append(said, "approved by "+d.ApprovedBy)
	}
	return strings.Join(said, " ")
}

// takenSaid is whether a rule was taken, in words.
func takenSaid(taken string) string {
	if taken == model.TakenYes {
		return "taken"
	}
	return taken
}

// ownLineSaid is one line of a linter file of the project: how it stands to
// the release, and where.
func ownLineSaid(d model.RuleDifference) string {
	how := "with another setting"
	switch d.Word {
	case model.OwnWeaker:
		how = "weaker than the release"
	case model.OwnUnjudged:
		how = "that can't be ranked against the release"
	case model.OwnAdded, model.OwnDiffers, model.OwnCovered, model.OwnTwice:
	}
	return fmt.Sprintf("own line %s at %s:%d", how, d.Path, d.Line)
}

// ownSaid marks a rule of the project's own, and one not yet in force as its
// draft.
func ownSaid(r model.ListedRule) string {
	switch {
	case !r.Own:
		return ""
	case r.Status == model.Proposed:
		return ", your own draft"
	}
	return ", your own"
}
