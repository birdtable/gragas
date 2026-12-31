package coreapi

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// movedBooks says which rulebooks of a pin of several stand at another version
// than the history at root last records for them: a person moves one by writing
// its version in the pin and taking the lock away, and the plan of init names
// it. None for a pin of one, or for a project with no history.
func movedBooks(p port.Ports, root model.Root, pin model.Pin) ([]string, error) {
	if len(pin.More) == 0 {
		return nil, nil
	}
	entries, _, err := format.ReadHistory(p.Tree, p.Schema, root, path.Dir(format.ProjectHistoryFile))
	if err != nil {
		return nil, fmt.Errorf("%s could not be read: %w", format.ProjectHistoryFile, err)
	}
	last := map[string]string{}
	for _, e := range entries {
		if at, ok := strings.CutPrefix(e.Entity, "release:"); ok {
			name, version, _ := strings.Cut(at, "@")
			last[name] = version
		}
	}
	var lines []string
	for _, e := range pin.Entries() {
		if was := last[e.Rulebook]; was != "" && was != e.Version {
			lines = append(lines, fmt.Sprintf("the rulebook %s moves from %s, which %s last records, to %s", e.Rulebook, was, format.ProjectHistoryFile, e.Version))
		}
	}
	return lines, nil
}

// replacedLines says which pin goes, and what of it stays.
func replacedLines(old *model.Pin, say func(string) string) []string {
	was := fmt.Sprintf("the pin it replaces: %s %s from %s, its parts %s", old.Rulebook, old.Version, shownSource(old.Source, say), strings.Join(old.Parts(), ", "))
	if kinds := old.Kinds(); len(kinds) > 0 {
		was += ", its kinds " + strings.Join(kinds, ", ")
	}
	lines := []string{was}
	return lines
}

// shownSource is source as a line says it, through say where there is one.
func shownSource(source string, say func(string) string) string {
	if say != nil {
		source = say(source)
	}
	return release.Shown(source)
}

// replacing are the lines of a plan that replaces a pin: the pin and why, and
// over several rulebooks each entry that goes, comes and stays.
func (f ProjectInit) replacing(say func(string) string) []string {
	old, why := f.replaced, f.replacedWhy
	if len(old.More) == 0 && len(f.More) == 0 {
		return append(replacedLines(old, say), replacedReason(old.Version, why[0]))
	}
	was := "the pin it replaces: its parts " + strings.Join(old.Parts(), ", ")
	if kinds := old.Kinds(); len(kinds) > 0 {
		was += ", its kinds " + strings.Join(kinds, ", ")
	}
	lines := []string{was}
	entries, cmds := old.Entries(), f.each()
	comes := func(v ProjectInit) string {
		return fmt.Sprintf("the entry that comes: %s %s from %s", v.Rulebook, v.Version, shownSource(v.Source, say))
	}
	for i, v := range cmds {
		switch {
		case i >= len(entries):
			lines = append(lines, comes(v))
		case why[i] == "":
			lines = append(lines, "the entry that stays: "+entries[i].Rulebook+" "+entries[i].Version)
		default:
			e := entries[i]
			lines = append(lines, fmt.Sprintf("the entry it replaces: %s %s from %s", e.Rulebook, e.Version, shownSource(e.Source, say)),
				replacedReason(e.Version+" of "+e.Rulebook, why[i]), comes(v))
		}
	}
	return lines
}

// droppedTitle says of the lines it heads that the new pin lacks them. They are
// not carried over, since the new release may not have the rules they name.
const droppedTitle = "The lines of the old pin that go: who still wants one writes it into the new pin"

// mostDropped is how many of those lines are named.
const mostDropped = 20

// droppedLines names the change, level, skip and take lines of a replaced pin, each by
// its word and what it names; init writes no such line. Nil for a pin with none.
func droppedLines(old *model.Pin, say func(string) string) []string {
	var lines []string
	add := func(word, names string) {
		if say != nil {
			names = say(names)
		}
		lines = append(lines, word+" "+release.Shown(names))
	}
	subject := func(name string) string { return model.SubjectDimension + ":" + name }
	for _, c := range old.Changes {
		add("change", c.Rule)
	}
	for _, l := range old.Levels {
		add("level", l.For)
	}
	for _, s := range old.Skips {
		switch {
		case s.Rule != "":
			add("skip", s.Rule)
		case s.Tag != "":
			add("skip", s.Tag)
		default:
			add("skip", subject(s.Subject))
		}
	}
	for _, t := range old.Take {
		if t.Rule != "" {
			add("take", t.Rule)
		} else {
			add("take", subject(t.Subject))
		}
	}
	if more := len(lines) - mostDropped; more > 0 {
		lines = append(lines[:mostDropped], fmt.Sprintf("and %d more", more))
	}
	return lines
}

// droppedSections is the section of a plan that names those lines, none where
// the pin has none.
func droppedSections(old *model.Pin, say func(string) string) []model.Section {
	lines := droppedLines(old, say)
	if lines == nil {
		return nil
	}
	return []model.Section{{Title: droppedTitle, Lines: droppedLines(old, nil), Shown: &model.Section{Title: droppedTitle, Lines: lines}}}
}

// droppedNamed is the dropped lines sections name, as the screen says them.
func droppedNamed(sections []model.Section) []string {
	for _, s := range sections {
		if s.Title == droppedTitle && s.Shown != nil {
			return s.Shown.Lines
		}
	}
	return nil
}

// replacedReason says why the pin of version goes: why, as holdsSource says it.
func replacedReason(version, why string) string {
	if why == notMade {
		why += ", so no project is set up on it"
	}
	return "release " + version + " " + why
}

// goes says whether a line of skip, level or change that names name is one of
// a rulebook whose entry goes. A bare rule id is the first rulebook's and
// book:id a later one's. A line that names a tag or a subject is the whole
// project's, and goes only where every entry does.
func (f ProjectInit) goes(name string) bool {
	entries := f.replaced.Entries()
	before, _, colon := strings.Cut(name, ":")
	if !colon {
		return name != "" && f.replacedWhy[0] != ""
	}
	for i := 1; i < len(entries); i++ {
		if entries[i].Rulebook == before {
			return f.replacedWhy[i] != ""
		}
	}
	return f.allGo()
}

func (f ProjectInit) allGo() bool {
	return !slices.Contains(f.replacedWhy, "")
}

// levelGoes is goes of a line of level, by what it is for: rule:<id> is its
// rule's, book:<name> is that rulebook's, and all, new and subject:<name> are
// the whole project's.
func (f ProjectInit) levelGoes(k model.PinLevel) bool {
	if name, ok := strings.CutPrefix(k.For, model.LevelForBook); ok {
		i := slices.IndexFunc(f.replaced.Entries(), func(e model.PinEntry) bool { return e.Rulebook == name })
		return i >= 0 && f.replacedWhy[i] != ""
	}
	if id, ok := strings.CutPrefix(k.For, model.LevelForRule); ok {
		return f.goes(id)
	}
	return f.allGo()
}

// skipGoes is goes of a line of skip.
func (f ProjectInit) skipGoes(s model.Skip) bool {
	if s.Rule != "" {
		return f.goes(s.Rule)
	}
	return f.allGo()
}

// linesGone says of each line of change, level and skip of the replaced pin
// whether it goes, in the pin's order. The file, the plan and the pin init
// builds with are all made from this.
func (f ProjectInit) linesGone() (change, level, skip []bool) {
	for _, c := range f.replaced.Changes {
		change = append(change, f.goes(c.Rule))
	}
	for _, l := range f.replaced.Levels {
		level = append(level, f.levelGoes(l))
	}
	for _, s := range f.replaced.Skips {
		skip = append(skip, f.skipGoes(s))
	}
	return change, level, skip
}

// linesThat is a pin that holds the lines of change, level and skip of the
// replaced pin that go, or with gone false those that stay.
func (f ProjectInit) linesThat(gone bool) model.Pin {
	change, level, skip := f.linesGone()
	return model.Pin{
		Changes: pickLines(f.replaced.Changes, change, gone),
		Levels:  pickLines(f.replaced.Levels, level, gone),
		Skips:   pickLines(f.replaced.Skips, skip, gone),
	}
}

func pickLines[T any](lines []T, goes []bool, gone bool) []T {
	var out []T
	for i, l := range lines {
		if goes[i] == gone {
			out = append(out, l)
		}
	}
	return out
}

// going is a pin that holds the lines of the replaced pin that go, the take of
// a later rulebook naming it.
func (f ProjectInit) going() model.Pin {
	out := f.linesThat(true)
	old := f.replaced
	for i, e := range old.Entries() {
		if f.replacedWhy[i] == "" {
			continue
		}
		for _, t := range e.Take {
			if i > 0 && t.Rule != "" {
				t.Rule = e.Rulebook + ":" + t.Rule
			}
			out.Take = append(out.Take, t)
		}
	}
	return out
}
