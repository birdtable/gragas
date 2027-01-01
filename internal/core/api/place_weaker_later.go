// What a plan says of the tools the record of weaker lines does not name: why
// their lines are not written to it, and the upgrade that writes them once the
// packages are installed.

package coreapi

import (
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const laterTitle = "After the packages are installed"

// laterStep is the step a plan that ran no tool leaves: an upgrade, once the
// packages are installed, for each tool it left that the record does not name.
// It is "" where there is none.
func (w weakerLines) laterStep() string {
	if w.seen == nil || len(w.seen.later) == 0 {
		return ""
	}
	record, ok := w.recordThere()
	if !ok {
		return ""
	}
	tools := slices.DeleteFunc(slices.Sorted(slices.Values(w.seen.later)), func(tool string) bool { return slices.Contains(record.Tools, tool) })
	if len(tools) == 0 {
		return ""
	}
	return "Once the packages are installed and these files are written and added to git, type gragas upgrade: it runs " + strings.Join(tools, ", ") + " and records your lines that are weaker than a rule"
}

// withLaterStep is notes with laterStep after them, where there is one.
func (w weakerLines) withLaterStep(notes []string) []string {
	if step := w.laterStep(); step != "" {
		return append(notes, step)
	}
	return notes
}

// recordThere is the record of weaker lines that is there, empty for none, and
// false where it does not read.
func (w weakerLines) recordThere() (project.WeakerRecord, bool) {
	var record project.WeakerRecord
	file := path.Join(w.l.Folder, weakerRecordPath)
	data, there, why, err := readPlaced(w.own.tree, w.l.Root, file)
	if err != nil || why != "" {
		return record, false
	}
	if there {
		if record, err = project.ParseWeakerRecord(file, data); err != nil {
			return record, false
		}
	}
	return record.Renamed(project.CurrentIDs(w.got.book().Rules)), true
}

// withUnmade is notes with each line of unmadeSection after them, under its
// title: an apply prints the notes and no plan, and ends done.
func (w weakerLines) withUnmade(notes []string) []string {
	for _, s := range w.unmadeSection() {
		for _, line := range s.Shown.Lines {
			notes = append(notes, s.Title+": "+line)
		}
	}
	return notes
}

// withUnwritten is notes with why the record is not written, where sections
// say so, under their title, for the same apply.
func withUnwritten(notes []string, sections []model.Section) []string {
	for _, s := range sections {
		if s.Title != unwrittenTitle {
			continue
		}
		if s.Shown != nil {
			s = *s.Shown
		}
		for _, line := range s.Lines {
			notes = append(notes, s.Title+": "+line)
		}
	}
	return notes
}

// unmadeSection says of each tool the record does not name why its lines are
// not written to it: none where each comparison ran.
func (w weakerLines) unmadeSection() []model.Section {
	if w.seen == nil || len(w.seen.failed) == 0 {
		return nil
	}
	record, ok := w.recordThere()
	if !ok {
		return nil
	}
	var rows []project.Said
	for _, tool := range slices.Sorted(maps.Keys(w.seen.failed)) {
		if slices.Contains(record.Tools, tool) {
			continue
		}
		line := tool + ": " + w.seen.failed[tool]
		rows = append(rows, func(say func(string) string) string { return say(line) })
	}
	return w.saidSection(unmadeTitle, rows)
}
