package coreapi

// The one plan of every project an upgrade moves, and what the run says of
// them: a nested project's words name its folder.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// leftTitle heads the projects a plan leaves as they are.
const leftTitle = "Projects left alone"

// nests says whether u is a nested project of a's, not the one the run is in.
func (a upgradingAll) nests(u upgrading) bool { return u.folder != a.folder }

// scope is the files the yes may write.
func (a upgradingAll) scope(ua UpgradeAsk, tree port.Tree) []string {
	var out []string
	for _, u := range a.each {
		out = append(append(out, upgradeScope(u.folder, ua)...), u.folders...)
		out = append(out, rootScope(tree, u.root, u.folder, ua.Project.Files.Lock)...)
	}
	return out
}

// targets are the files the yes writes, a project after a project.
func (a upgradingAll) targets() []model.Target {
	if a.done {
		return nil
	}
	var out []model.Target
	for _, u := range a.each {
		out = append(out, u.targets...)
	}
	return out
}

// plan is what the plan of a holds: the files it depends on, each once, what
// changes, and what it says.
func (a upgradingAll) plan(pl model.Plan, mask func(string) string) model.Plan {
	var weaker, runs, nested []model.Section
	for _, u := range a.each {
		for _, in := range u.inputs {
			if !slices.Contains(pl.Inputs, in) {
				pl.Inputs = append(pl.Inputs, in)
			}
		}
		delta, sections := u.plan()
		if !a.nests(u) {
			pl.Delta, pl.Sections, weaker = delta, sections, u.weaker
			if len(u.runLines.Lines) > 0 {
				runs = []model.Section{u.runLines}
			}
			continue
		}
		for _, c := range delta.Changes {
			if !strings.HasPrefix(c.Entity, "file:") {
				c.Entity += " in " + u.folder
			}
			pl.Delta.Changes = append(pl.Delta.Changes, c)
		}
		nested = append(nested, sectionsIn(u.folder, append(sections, u.runLines), mask)...)
		weaker = joinedWeaker(weaker, u.folder, u.weaker, mask)
	}
	pl.Sections = slices.Concat(pl.Sections, weaker, runs, nested)
	if len(a.left) > 0 {
		pl.Sections = append(pl.Sections, inBothForms(mask, func(say func(string) string) []model.Section {
			return []model.Section{{Title: leftTitle, Lines: a.leftLines(say)}}
		})...)
	}
	return pl
}

// plan is what changes in the project u, and what a plan says of it but for its
// weaker lines and the lines a CI job runs.
func (u upgrading) plan() (model.Delta, []model.Section) {
	delta, sections := project.PlanUpgrade(u.in)
	delta.Changes = append(delta.Changes, u.agents.Delta.Changes...)
	sections = slices.Concat(sections, u.code.sections(), u.agents.Sections, u.plugins.sections(), u.places, u.onCI, []model.Section{u.row}, u.warning)
	return delta, sections
}

// sectionsIn are the sections of the nested project in dir, each titled with
// that folder.
func sectionsIn(dir string, sections []model.Section, mask func(string) string) []model.Section {
	out := make([]model.Section, 0, len(sections))
	for _, s := range sections {
		if len(s.Lines) == 0 {
			continue
		}
		s.Title = dir + ": " + s.Title
		if s.Shown != nil {
			s.Shown = &model.Section{Title: saidBy("/", dir, mask) + ": " + s.Shown.Title, Lines: s.Shown.Lines}
		}
		out = append(out, s)
	}
	return out
}

// joinedWeaker is have with the weaker lines of the project in dir: a line that
// names its file joins the section of its title, so a reader of the plan finds
// every one under it, and any other section is titled with the folder.
func joinedWeaker(have []model.Section, dir string, more []model.Section, mask func(string) string) []model.Section {
	out := slices.Clone(have)
	for _, s := range more {
		if s.Title != weakerTitle && s.Title != coveredTitle || s.Shown == nil {
			out = append(out, sectionsIn(dir, []model.Section{s}, mask)...)
			continue
		}
		at := slices.IndexFunc(out, func(o model.Section) bool { return o.Title == s.Title && o.Shown != nil })
		if at < 0 {
			out = append(out, s)
			continue
		}
		out[at].Lines = slices.Concat(out[at].Lines, s.Lines)
		out[at].Shown = &model.Section{Title: s.Title, Lines: slices.Concat(out[at].Shown.Lines, s.Shown.Lines)}
	}
	return out
}

// leftLines is a line for each project left alone.
func (a upgradingAll) leftLines(say func(string) string) []string {
	out := make([]string, len(a.left))
	for i, said := range a.left {
		out[i] = said(say)
	}
	return out
}

// records are the lines of the yes in the history of each project, in a's order.
func (a upgradingAll) records(p port.Ports, y model.Yes) ([]model.Target, error) {
	out := make([]model.Target, 0, len(a.each))
	for _, u := range a.each {
		t, err := format.ProjectRecord(p.Tree, p.Schema, u.root, u.folder,
			format.Entry{Kind: "upgrade", Entity: "release:" + u.in.Rulebook + "@" + u.in.To}, u.code.entries()...)(y)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// refusedOpen is the first refusal of a yes some project still needs, nil for
// none.
func (a upgradingAll) refusedOpen(applies string) error {
	for _, u := range a.each {
		if err := refusedOpen(applies, u.code, u.plugins); err != nil {
			return err
		}
	}
	return nil
}

// firstOpen is the first yes some project still needs, "" for none.
func (a upgradingAll) firstOpen(applies string) (string, wayOn) {
	for _, u := range a.each {
		if why, way := firstOpen(u.code, applies, u.plugins); why != "" {
			return why, way
		}
	}
	return "", wayOn{}
}

// closing is what the applied run says, and the line to type next.
func (a upgradingAll) closing(run string) (what, next string) {
	var nested, lost, kept []string
	for _, u := range a.each {
		lost, kept = append(lost, u.lost...), append(kept, u.kept...)
		if a.nests(u) {
			nested = append(nested, saidBy("/", u.folder, u.in.Say))
		}
	}
	u := a.each[0]
	who := "the project"
	switch {
	case a.nests(u):
		who = "the nested project in " + strings.Join(nested, " and the one in ")
	case len(nested) > 0:
		who += " and the nested one in " + strings.Join(nested, " and the one in ")
	}
	is := " is"
	if len(a.each) > 1 {
		is = " are"
	}
	return who + is + " at release " + u.in.Say(u.in.To) + " of " + u.in.Say(u.in.Rulebook) + alsoLeft(kept) + putBack(lost, run), "gragas check"
}

// openBelow are the nested projects' open questions, each naming its folder.
func (a upgradingAll) openBelow(mask func(string) string) []string {
	var out []string
	for _, u := range a.each {
		if !a.nests(u) {
			continue
		}
		in := saidBy("/", u.folder, mask) + ": "
		for _, row := range u.open {
			out = append(out, in+row)
		}
	}
	return out
}

// notes are what a run that shows no plan says: the notes on the placed files,
// and each project left alone.
func (a upgradingAll) notes(mask func(string) string) []string {
	var out []string
	for _, u := range a.each {
		if !a.nests(u) {
			out = append(out, u.notes...)
			continue
		}
		in := saidBy("/", u.folder, mask) + ": "
		for _, note := range u.notes {
			out = append(out, in+note)
		}
		if len(u.ci.Lines)+len(u.ci.Files) > 0 {
			out = append(out, in+"its lock gets its first gragas row, and `gragas check` in that folder says what its CI lacks")
		}
	}
	for _, line := range a.leftLines(mask) {
		out = append(out, "left alone: "+line)
	}
	return out
}

// ci is what init says of the CI of the project the run is in, nothing where it
// does not move. A nested one's is a note.
func (a upgradingAll) ci() model.ProjectWiring {
	if len(a.each) == 0 || a.nests(a.each[0]) {
		return model.ProjectWiring{}
	}
	return a.each[0].ci
}

// asked are the lines a person is asked to add.
func (a upgradingAll) asked(mask func(string) string) []model.WiringLine {
	var out []model.WiringLine
	for _, u := range a.each {
		out = append(out, a.placed(u, u.asked, mask)...)
	}
	return out
}

// moved are the lines that differ between the releases, over every project.
func (a upgradingAll) moved(mask func(string) string) AskedLines {
	var out AskedLines
	for i, u := range a.each {
		m := u.moved
		if i == 0 && !a.nests(u) {
			out = m
			continue
		}
		if m.Unknown != "" {
			m.Unknown = "in " + saidBy("/", u.folder, mask) + " " + m.Unknown
		}
		if i == 0 {
			out = AskedLines{From: m.From, To: m.To}
		}
		if len(m.New) > 0 && m.From != out.From {
			out.From = "the release each project was at"
		}
		out.New = slices.Concat(out.New, a.placed(u, m.New, mask))
		out.Changed = slices.Concat(out.Changed, a.placed(u, m.Changed, mask))
		out.Gone = slices.Concat(out.Gone, a.placed(u, m.Gone, mask))
		out.CIStep, out.Unknown = firstSaid(out.CIStep, m.CIStep), firstSaid(out.Unknown, m.Unknown)
	}
	return out
}

// placed are lines of the project u, each saying the folder of a nested one and
// naming its file from the folder of the project the run is in.
func (a upgradingAll) placed(u upgrading, lines []model.WiringLine, mask func(string) string) []model.WiringLine {
	if !a.nests(u) {
		return lines
	}
	below := strings.TrimPrefix(u.folder, a.folder+"/")
	if a.folder == "" {
		below = u.folder
	}
	at := func(l model.WiringLine) model.WiringLine {
		l.Where += ", in the folder " + saidBy("/", u.folder, mask)
		switch {
		case path.Dir(l.Place.File) == gitHooks:
			l.Place = model.WiringPlace{How: l.Place.How, Unknown: "git's hooks are those of the whole repository"}
		case l.Place.File != "":
			l.Place.File = path.Join(below, l.Place.File)
		}
		return l
	}
	out := make([]model.WiringLine, len(lines))
	for i, l := range lines {
		out[i] = at(l)
		if l.Was != nil {
			was := at(*l.Was)
			out[i].Was = &was
		}
	}
	return out
}
