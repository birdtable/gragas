package coreapi

// The lines of the project's own linter files that are weaker than a rule, as
// a plan names them (spec S42). Nothing is written to those files.

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// weakerLines is what a plan is asked to name them from.
type weakerLines struct {
	own  ownSettings
	l    project.Loaded
	got  pinnedRelease
	from toPlace // with the files as they are built
	in   []unit
}

const weakerTitle = "Your lines that are weaker than a rule, each to take out of your file"

// weakerNamed is the weaker lines sections name, as the screen says them: a
// document is read by others, as a screen is.
func weakerNamed(sections []model.Section) []string {
	for _, s := range sections {
		if s.Title == weakerTitle && s.Shown != nil {
			return s.Shown.Lines
		}
	}
	return nil
}

// section is the section of a plan that names each weaker line, none where no
// line is weaker. A tool whose lines are not compared is said nothing of: check
// says why.
func (w weakerLines) section(ctx context.Context) []model.Section {
	// a plugin that is not approved yet is not run
	if w.own.release != nil && len(w.own.release.open) > 0 {
		return nil
	}
	var ask ProjectAsk
	ask.Plugins.Plugins, ask.Plugins.Root = w.own.plugins, w.own.at
	c := &placedCheck{tree: w.own.tree, l: w.l, ask: ask, from: w.from, read: &w.got, units: w.in}
	var rows []project.Said
	for _, tool := range w.from.tools() {
		rows = append(rows, w.tool(ctx, c, tool)...)
	}
	if len(rows) == 0 {
		return nil
	}
	const title = weakerTitle
	// the plan holds the true words and the screen the masked ones, so a
	// list neither changes the plan's digest nor hides that it masked one
	lines, shown := make([]string, len(rows)), make([]string, len(rows))
	for i, row := range rows {
		lines[i], shown[i] = row(asIs), row(w.own.say)
	}
	return []model.Section{{Title: title, Lines: lines, Shown: &model.Section{Title: title, Lines: shown}}}
}

// tool is one row for each weaker line of tool.
func (w weakerLines) tool(ctx context.Context, c *placedCheck, tool string) []project.Said {
	var built []project.PlaceFile
	keeps := false
	for _, f := range w.from.files {
		if f.Tool == tool {
			built = append(built, f)
			keeps = keeps || f.Own != ""
		}
	}
	linters, _ := c.linterFiles(tool, built)
	if !keeps && len(linters) == 0 {
		return nil
	}
	req, _, err := c.compareRequest(ctx, tool, built, linters)
	if err != nil {
		return nil
	}
	chosen, err := chosenPlugins(ctx, w.own.plugins, w.own.at, w.from.tested)
	if err != nil {
		return nil
	}
	// a plugin that is handed what the tool prints is not asked here, where
	// nothing runs the tool: check asks it
	pl := chosen[tool]
	if pl != nil && slices.Contains(pl.Manifest().Needs, plugin.FeatureBuiltResults) {
		pl, err = nil, errors.New("check asks it")
	}
	var got plugin.CompareResponse
	if err == nil {
		got, err = comparedBy(ctx, pl, req)
	}
	if closed := closePresetPlugins(chosen); err != nil || closed != nil {
		return nil
	}
	var out []project.Said
	for _, line := range got.Lines {
		if line.Verdict != plugin.VerdictWeaker {
			continue
		}
		out = append(out, weakerRow(tool, w.l.Pin.Version, line, heldText(req.Own, line)))
	}
	return out
}

// weakerRow says one weaker line, holding text where it was read.
func weakerRow(tool, version string, line plugin.CompareLine, text string) project.Said {
	return func(say func(string) string) string {
		word := func(s string) string { return plugin.Shown(say(s)) }
		value := func(s string) string {
			if holdsLogin(s) {
				return loginNotShown
			}
			return plugin.Shown(saidValues(sayNoLogin(s), say))
		}
		row := plugin.Shown(saidBy("/", line.File, say)) + ":" + strconv.Itoa(line.Line) + ": " + word(tool) + " " + word(line.Rule)
		if theirs := canonText(line.Theirs); theirs != "" {
			row += " is " + value(theirs) + " in your line"
		}
		if ours := canonText(line.Ours); ours != "" {
			row += ", and release " + word(version) + " asks " + value(ours)
		}
		row += "; take out " + lineSpan(line)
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
