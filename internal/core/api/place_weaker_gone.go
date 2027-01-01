package coreapi

// The recorded lines that are gone from their files, which a write of the record
// keeps so that gragas leave can print them. They excuse nothing.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unheldWeaker answers the places in gone, each with a text as those in stay, of
// the lines their files below root do not hold (project.Unheld), and why of each
// of those files that could not be read, "" where it is not there.
func unheldWeaker(tree port.Tree, root model.Root, stay, gone []project.WeakerLine) (out []int, why map[string]string) {
	at := map[string][]int{}
	for i, l := range gone {
		at[l.File] = append(at[l.File], i)
	}
	why = map[string]string{}
	for file, places := range at {
		data, there, reason, err := readPlaced(tree, root, file)
		switch {
		case err != nil:
			why[file] = err.Error()
		case reason != "":
			why[file] = reason
		case !there:
			why[file] = ""
		}
		of := make([]project.WeakerLine, len(places))
		for i, p := range places {
			of[i] = gone[p]
		}
		beside := slices.DeleteFunc(slices.Clone(stay), func(l project.WeakerLine) bool { return l.File != file })
		for _, i := range project.Unheld(data, beside, of) {
			out = append(out, places[i])
		}
	}
	slices.Sort(out)
	return out, why
}

// textAndValues are lines with a text of a file, and the values that have none.
func textAndValues(lines []project.WeakerLine) (texts, values []project.WeakerLine) {
	for _, l := range lines {
		if l.Text == "" {
			values = append(values, l)
		} else {
			texts = append(texts, l)
		}
	}
	return texts, values
}

// goneLines are the gone lines of the record as it is written: those it had and
// those that leave record's lines now, less each that is back in its file. next
// are the lines that stay, which the file's lines answer for first. A value has
// no line: it is back where the comparisons saw it again.
func (s *weakerSeen) goneLines(tree port.Tree, root model.Root, record project.WeakerRecord, next []project.WeakerLine) []project.WeakerLine {
	// next is part of record.Lines, so what next does not answer is dropped
	dropped, _ := project.MatchWeaker(next, record.Lines)
	all := slices.Clone(record.Gone)
	for _, i := range dropped {
		all = append(all, record.Lines[i])
	}
	texts, values := textAndValues(project.EachOnce(all))
	stayTexts, stayValues := textAndValues(next)
	var out []project.WeakerLine
	missing, _ := unheldWeaker(tree, root, stayTexts, texts)
	for _, i := range missing {
		out = append(out, texts[i])
	}
	notBack, _ := project.MatchWeaker(s.there, slices.Concat(stayValues, values))
	for _, i := range notBack {
		if i >= len(stayValues) {
			out = append(out, values[i-len(stayValues)])
		}
	}
	return out
}
