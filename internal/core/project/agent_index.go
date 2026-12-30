package project

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// AgentIndexBudget is the most bytes of the index. It is 4096, about a
// thousand tokens, because a harness loads the index into every session,
// whatever the session is about. The index does not grow with the rulebook:
// past the budget it says less of each subject. An index that names every rule
// no tool checks must fit half of it, so only a small rulebook's does.
const AgentIndexBudget = 4096

// ReviewFileBudget is the most bytes of the review file. A reviewer loads it
// once for a review, with the examples, so it holds four times what the index
// does. A reviewer may take the file in as a skill file, which one such tool
// reads only up to 30000 bytes.
const ReviewFileBudget = 16384

// flatSubjects is the most subject lines an index lists without a heading for
// each dimension.
const flatSubjects = 8

const agentIndexHead = "# The rules of this project\n\n" +
	"gragas holds them. `gragas explain <path>` gives the rules a file is held to, and `gragas explain <id>` explains one rule.\n" +
	"Each subject says how many of its rules no tool checks: those are yours to hold.\n"

// AgentIndex is the index of subjects, which come in dimension then tag order.
// It says as much of each as budget bytes take: a line a subject with the rules
// no tool checks under it, where that is half the budget or less; else a line a
// subject; else a line a dimension naming its subjects; else a line a
// dimension with its totals. An index of few subjects has no heading for each
// dimension.
func AgentIndex(subjects []model.IndexSubject, budget int) string {
	out := indexText(subjects, ruleLines)
	if len(out) <= budget/2 {
		return out
	}
	for _, level := range []func([]model.IndexSubject) []string{subjectLines, dimensionLines, totalLines} {
		out = indexText(subjects, level)
		if len(out) <= budget {
			break
		}
	}
	return out
}

// indexText is the head, the subjects of source files and then those of the
// repository, each written by level.
func indexText(subjects []model.IndexSubject, level func([]model.IndexSubject) []string) string {
	var files, repository []model.IndexSubject
	for _, s := range subjects {
		if s.Repository {
			repository = append(repository, s)
		} else {
			files = append(files, s)
		}
	}
	out := []string{agentIndexHead}
	for _, sec := range []struct {
		title string
		in    []model.IndexSubject
	}{{"Source files", files}, {"The repository", repository}} {
		if len(sec.in) > 0 {
			out = append(out, "\n## "+sec.title+"\n\n"+strings.Join(level(sec.in), "\n")+"\n")
		}
	}
	return strings.Join(out, "")
}

func subjectLines(in []model.IndexSubject) []string {
	return eachSubject(in, false)
}

func ruleLines(in []model.IndexSubject) []string {
	return eachSubject(in, true)
}

// eachSubject is a line a subject of in, with its unchecked rules under it
// where rules is true.
func eachSubject(in []model.IndexSubject, rules bool) []string {
	var out []string
	for i, s := range in {
		if len(in) > flatSubjects && (i == 0 || in[i-1].Dimension != s.Dimension) {
			out = append(out, "### "+dimensionName(s.Dimension))
		}
		line := fmt.Sprintf("- %s: %d not checked by a tool", subjectName(s), s.Unchecked)
		if s.Guide {
			line += ", has a guide"
		}
		out = append(out, line)
		if rules {
			for _, r := range s.Open {
				out = append(out, "  - "+r)
			}
		}
	}
	return out
}

func dimensionLines(in []model.IndexSubject) []string {
	return byDimension(in, func(d []model.IndexSubject) string {
		names := make([]string, len(d))
		for i, s := range d {
			names[i] = fmt.Sprintf("%s %d", subjectName(s), s.Unchecked)
			if s.Guide {
				names[i] += " (guide)"
			}
		}
		return strings.Join(names, ", ")
	})
}

func totalLines(in []model.IndexSubject) []string {
	return byDimension(in, func(d []model.IndexSubject) string {
		return fmt.Sprintf("%d subjects", len(d))
	})
}

// byDimension is one line a dimension of in, which is in dimension order.
func byDimension(in []model.IndexSubject, say func([]model.IndexSubject) string) []string {
	var out []string
	for len(in) > 0 {
		n := slices.IndexFunc(in, func(s model.IndexSubject) bool { return s.Dimension != in[0].Dimension })
		if n < 0 {
			n = len(in)
		}
		out = append(out, "- "+dimensionName(in[0].Dimension)+": "+say(in[:n]))
		in = in[n:]
	}
	return out
}

func dimensionName(d string) string {
	if d == "" {
		return "no dimension"
	}
	return d
}

func subjectName(s model.IndexSubject) string {
	if s.Tag == "" {
		return "rules with no subject"
	}
	return s.Tag
}
