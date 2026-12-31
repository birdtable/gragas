package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// added are the tools whose comments this plan writes: those counted that
// record does not mark.
func (s commentSeen) added(record project.WeakerRecord) []string {
	if s.why != "" || s.unheld != "" {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.tools), func(tool string) bool { return slices.Contains(record.CommentTools, tool) })
}

// kept are the recorded comments that stay: a counted tool's goes with its
// comment, and none comes in.
func (s commentSeen) kept(recorded []project.WeakerLine) []project.WeakerLine {
	left := map[project.WeakerLine]int{}
	for _, l := range s.there {
		left[l]++
	}
	var out []project.WeakerLine
	for _, l := range recorded {
		if s.why == "" && slices.Contains(s.tools, l.Tool) {
			at := l
			if left[at] == 0 {
				at.Rule = ""
			}
			if left[at] == 0 {
				continue
			}
			left[at]--
		}
		out = append(out, l)
	}
	return out
}

// write puts into next the comments of record that stay and those of the tools
// written now, and answers the plan's words for what changes.
func (s commentSeen) write(record project.WeakerRecord, next *project.WeakerRecord) []string {
	added := s.added(record)
	next.CommentTools = slices.Concat(record.CommentTools, added)
	next.Comments = s.kept(record.Comments)
	gone := len(record.Comments) - len(next.Comments)
	news := 0
	for _, l := range s.open {
		if slices.Contains(added, l.Tool) {
			next.Comments, news = append(next.Comments, l), news+1
		}
	}
	var said []string
	switch {
	case len(added) == 0:
	case news > 0:
		said = append(said, fmt.Sprintf("records your comments that switch a rule off (%d) for %s: each fails nothing until it changes", news, strings.Join(added, ", ")))
	default:
		said = append(said, "records no comment that switches a rule off for "+strings.Join(added, ", ")+": one fails from now on")
	}
	if gone > 0 {
		said = append(said, fmt.Sprintf("drops recorded comments that are gone from your files (%d)", gone))
	}
	return said
}

const commentsUncounted = "Your comments that switch a rule off, not recorded"

// unrecorded says why a tool gets no mark, nothing where the comments were
// counted.
func (w weakerLines) unrecorded() []model.Section {
	if w.seen == nil {
		return nil
	}
	c := w.seen.comments
	why := c.why
	if why == "" {
		why = c.unheld
	}
	tools := slices.DeleteFunc(slices.Clone(c.tools), func(tool string) bool { return slices.Contains(c.marked, tool) })
	if why == "" || len(tools) == 0 {
		return nil
	}
	return w.saidSection(commentsUncounted, []project.Said{func(say func(string) string) string {
		return strings.Join(tools, ", ") + ": " + say(why) + ", so they are judged by the merge base alone"
	}})
}
