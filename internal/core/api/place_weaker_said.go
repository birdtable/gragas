package coreapi

// The rows that say which of the project's own lines are weaker than a rule.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// coveredRow is said, a weaker line, with how long it is kept.
func coveredRow(said project.Said, day string) project.Said {
	return func(say func(string) string) string {
		if day == "" {
			return said(say) + "; kept for good"
		}
		return said(say) + "; kept to " + day
	}
}

// weakerSaid says one weaker line and what the release asks instead.
func weakerSaid(tool, version string, line plugin.CompareLine) project.Said {
	return func(say func(string) string) string {
		word := func(s string) string { return plugin.Shown(say(s)) }
		value := func(s string) string {
			if holdsLogin(s) {
				return loginNotShown
			}
			return plugin.Shown(saidValues(sayNoLogin(s), say))
		}
		row := plugin.Shown(saidBy("/", line.File, say))
		// a config that is code has a value in force and no line
		held := "config"
		if line.Line > 0 {
			row, held = row+":"+strconv.Itoa(line.Line), "line"
		}
		row += ": " + word(tool) + " " + word(line.Rule)
		if theirs := canonText(line.Theirs); theirs != "" {
			row += " is " + value(theirs) + " in your " + held
		}
		if ours := canonText(line.Ours); ours != "" {
			row += ", and release " + word(version) + " asks " + value(ours)
		}
		return row
	}
}

// weakerRow is said with what to take out, holding text where it was read.
func weakerRow(said project.Said, line plugin.CompareLine, text string) project.Said {
	return func(say func(string) string) string {
		if line.Line <= 0 {
			return said(say) + "; take it out"
		}
		row := said(say) + "; take out " + lineSpan(line)
		if text != "" {
			row += ": " + saidLine(text, say)
		}
		return row
	}
}

// lineSpan is the line or lines line stands on.
func lineSpan(line plugin.CompareLine) string {
	if line.EndLine > line.Line {
		return "lines " + strconv.Itoa(line.Line) + " to " + strconv.Itoa(line.EndLine)
	}
	return "line " + strconv.Itoa(line.Line)
}

// heldText is what the file of line holds there, each line trimmed, and ""
// where files does not hold it.
func heldText(files []plugin.File, line plugin.CompareLine) string {
	for _, f := range files {
		if f.Path != line.File || f.Data.Text == nil {
			continue
		}
		all := strings.Split(*f.Data.Text, "\n")
		if line.Line < 1 || line.Line > len(all) {
			return ""
		}
		end := min(max(line.EndLine, line.Line), len(all))
		parts := make([]string, 0, end-line.Line+1)
		for _, l := range all[line.Line-1 : end] {
			parts = append(parts, strings.TrimSpace(l))
		}
		return strings.Join(parts, " ")
	}
	return ""
}

// withNew is a new slice of have and each of more that it does not hold.
func withNew[T comparable](have, more []T) []T {
	out := slices.Clone(have)
	for _, m := range more {
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}
