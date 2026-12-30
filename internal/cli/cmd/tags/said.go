package tags

import (
	"strconv"

	"github.com/birdtable/gragas/internal/model"
)

// said is the answer of bare tags in words.
func said(t model.TagSuggestions) []string {
	if t.Note != "" {
		return []string{t.Note}
	}
	var out []string
	if len(t.Units) > 0 {
		out = append(out, "a tag is added to the pin for the whole project, not for one folder")
	}
	for _, u := range t.Units {
		dir := u.Dir
		if dir == "." {
			dir = "the project's root"
		}
		out = append(out, "in "+dir+":")
		for _, s := range u.Suggested {
			out = append(out, row(s))
		}
	}
	for _, g := range t.Unseen {
		row := g.Tag + ": chosen, no sign left"
		if g.Remove != "" {
			row += ": " + g.Remove
		}
		out = append(out, row)
	}
	if len(out) == 0 {
		nothing := "the pin holds every tag the files show"
		if len(t.Unread) > 0 {
			nothing = "no tag is suggested from what was read"
		}
		out = append(out, nothing)
	}
	for _, u := range t.Unread {
		out = append(out, u.Why+"; no tag was looked for in it")
	}
	for _, dir := range t.LeftOut {
		out = append(out, dir+": a project with a pin of its own, left out here; in it, run gragas tags")
	}
	return out
}

// row is one suggested tag in words.
func row(s model.SuggestedTag) string {
	row := "  " + s.Tag + ": seen in " + s.File
	if s.Dependency != "" {
		row += " (depends on " + s.Dependency + ")"
	}
	if s.More > 0 {
		row += " and " + strconv.Itoa(s.More) + " more"
	}
	switch s.Rules {
	case 0:
		row += "; no rule would begin to apply"
	case 1:
		row += "; 1 rule would begin to apply"
	default:
		row += "; " + strconv.Itoa(s.Rules) + " rules would begin to apply"
	}
	if s.Add != "" {
		row += ": " + s.Add
	}
	return row
}
