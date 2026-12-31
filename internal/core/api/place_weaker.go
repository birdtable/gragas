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
	// seen takes what the record of weaker lines is written from, nil where
	// the plan writes none
	seen *weakerSeen
	// run is what runs a tool whose plugin is handed what the tool prints, as
	// check runs it: nil where the plan runs no tool
	run *ProjectAsk
	// drafts takes the lines no rule explains, nil but in init's plan
	drafts *drafts
}

const (
	weakerTitle  = "Your lines that are weaker than a rule, each to take out of your file"
	coveredTitle = "Your lines the pin's skip covers"
)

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

// draftsNamed is the drafts sections hold, as the screen says them.
func draftsNamed(sections []model.Section) []string {
	for _, s := range sections {
		if s.Title == draftsTitle && s.Shown != nil {
			return s.Shown.Lines
		}
	}
	return nil
}

// section is the sections of a plan that name each weaker line: the ones to
// take out, and the ones a skip of the pin covers, none where no line is
// weaker. A tool whose lines are not compared is said nothing of: check says
// why.
func (w weakerLines) section(ctx context.Context) []model.Section {
	w.own.keep.comparing()
	// a plugin that is not approved yet is not run
	if w.own.release != nil && len(w.own.release.open) > 0 {
		for _, tool := range w.from.tools() {
			w.notCompared(tool, errors.New("a plugin is not approved yet, so your files were not compared"))
		}
		return w.unmadeSection()
	}
	c := w.comparing()
	var weaker, covered []project.Said
	for _, tool := range w.from.tools() {
		rows, kept := w.tool(ctx, c, tool)
		weaker, covered = append(weaker, rows...), append(covered, kept...)
	}
	out := slices.Concat(w.saidSection(weakerTitle, weaker), w.saidSection(coveredTitle, covered), w.unmadeSection())
	if w.drafts != nil {
		out = append(out, w.saidSection(draftsTitle, w.drafts.said())...)
	}
	if step := w.laterStep(); step != "" {
		out = append(out, w.saidSection(laterTitle, []project.Said{func(say func(string) string) string { return say(step) }})...)
	}
	return out
}

// comparing is what the project's own lines are compared with.
func (w weakerLines) comparing() *placedCheck {
	// compare is handed the pin's skipped rules too: a plugin names no line
	// for a rule it is not handed, and a covered line would go unsaid
	bare := w.l
	bare.Pin.Skips = nil
	var ask ProjectAsk
	if w.run != nil {
		ask = *w.run
	}
	ask.Plugins.Plugins, ask.Plugins.Root = w.own.plugins, w.own.at
	// init has no run of its own: the folders are where its builds took them
	ask.Readers.Folders = w.own.folders
	// init and preset hand no run, and an upgrade that moves the release has
	// none: each judges the pin's lines on the day the project's settings hold
	if day := w.own.day; ask.Today == nil {
		ask.Today = func() string { return day }
	}
	// a config that is not read makes a row of check's, which the plan takes its
	// reason from: check's rules count for nothing here
	return &placedCheck{tree: w.own.tree, l: bare, ask: ask, from: w.from, read: &w.got, units: w.in, modules: w.own.modules,
		rulesOf: func(string) (int, []model.RuleID) { return 0, nil }}
}

// saidSection is the section title of rows, none for no row. The plan holds the
// true words and the screen the masked ones, so a list neither changes the
// plan's digest nor hides that it masked one.
func (w weakerLines) saidSection(title string, rows []project.Said) []model.Section {
	if len(rows) == 0 {
		return nil
	}
	lines, shown := make([]string, len(rows)), make([]string, len(rows))
	for i, row := range rows {
		lines[i], shown[i] = row(asIs), row(w.own.say)
	}
	return []model.Section{{Title: title, Lines: lines, Shown: &model.Section{Title: title, Lines: shown}}}
}

// tool is one row for each weaker line of tool: those to take out, and those a
// skip covers.
func (w weakerLines) tool(ctx context.Context, c *placedCheck, tool string) (weaker, covered []project.Said) {
	for _, a := range w.compared(ctx, c, tool) {
		for _, line := range a.got.Lines {
			w.own.keep.compared(line)
			if line.Verdict == plugin.VerdictExtra && w.drafts != nil {
				w.drafts.add(tool, line, func() string { return heldText(a.files, line) })
			}
			if line.Verdict != plugin.VerdictWeaker {
				continue
			}
			said := weakerSaid(tool, w.l.Pin.Version, line)
			row := weakerRow(said, line, heldText(a.files, line))
			at := lineAsked(line, w.l.Folder)
			day, kept := w.standing(at)
			if w.seen != nil && line.Looser != nil {
				w.seen.take(weakerOf(tool, line, a.files, string(c.l.Root)), line.Line, !kept && !w.answered(at))
			}
			switch {
			case kept:
				covered = append(covered, coveredRow(said, day))
			case w.answered(at):
				// it is among the lines the plan keeps
			default:
				weaker = append(weaker, row)
				w.leaveOpen(at, line, row)
			}
		}
	}
	return weaker, covered
}

// lineAsked is line as the question holds it in the project of folder. A line of no
// rule is named and not asked about, and so is one that holds only beside the
// project: with no folder it would read as one of the whole project.
func lineAsked(line plugin.CompareLine, folder string) project.WeakLine {
	at := project.WeakLine{Folders: asProjectNames(line.Folders, folder)}
	if line.Rule != "" && (len(line.Folders) == 0 || len(at.Folders) > 0) {
		at.Rules = []model.RuleID{model.RuleID(line.Rule)}
	}
	return at
}

// skips are the pin's lines of skip, each rule by its id.
func (w weakerLines) skips() []model.Skip {
	return project.SkipsByRuleID(w.l.Pin.Skips, w.got.book.Rules)
}

// standing is whether the pin's skips cover line, and to which day.
func (w weakerLines) standing(line project.WeakLine) (string, bool) {
	skips := w.skips()
	if len(line.Rules) == 0 || len(line.Open(skips, w.own.keep.today)) > 0 {
		return "", false
	}
	return line.KeptTo(skips, w.own.keep.today), true
}

// answered is whether the skips answered for in this run cover line.
func (w weakerLines) answered(line project.WeakLine) bool {
	return len(line.Rules) > 0 &&
		len(line.Open(slices.Concat(w.skips(), w.own.keep.added), w.own.keep.today)) == 0
}

// leaveOpen has at, the line said as row, open to ask. The rules one line of
// a file is behind are asked about together.
func (w weakerLines) leaveOpen(at project.WeakLine, line plugin.CompareLine, row project.Said) {
	open := at.Open(slices.Concat(w.skips(), w.own.keep.added), w.own.keep.today)
	if len(open) == 0 {
		return
	}
	say := w.own.say
	ask := OpenLine{Row: row(say), File: saidBy("/", line.File, say), Pin: saidBy("/", w.own.keep.pin, say), file: line.File, line: at, standing: w.skips()}
	if line.Line > 0 {
		ask.Span = lineSpan(line)
	}
	for _, rule := range open {
		ask.Rules = append(ask.Rules, say(string(rule)))
	}
	if !slices.Contains(at.Folders, "") {
		for _, folder := range at.Folders {
			ask.Folders = append(ask.Folders, saidBy("/", folder, say))
		}
	}
	same := slices.IndexFunc(w.own.keep.open, func(o OpenLine) bool {
		return ask.Span != "" && o.file == ask.file && o.Span == ask.Span && slices.Equal(o.line.Folders, at.Folders)
	})
	if same < 0 {
		w.own.keep.open = append(w.own.keep.open, ask)
		return
	}
	into := &w.own.keep.open[same]
	into.line.Rules = withNew(into.line.Rules, at.Rules)
	// from the true rules: two that are shown alike are two rules
	into.Rules = nil
	for _, rule := range into.line.Open(slices.Concat(w.skips(), w.own.keep.added), w.own.keep.today) {
		into.Rules = append(into.Rules, say(string(rule)))
	}
}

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
