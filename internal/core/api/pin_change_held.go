package coreapi

import (
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// givenValues are the values the pin's change gives settings, which a config is
// held against in place of the release's. The zero value gives none.
type givenValues []givenValue

// givenValue is the value of one setting, in the folders its line covers,
// counted from the repository's root.
type givenValue struct {
	tool, key string
	value     any
	folders   []string
}

// givenBy are the values of the pin's lines of change under book, judged on
// day. folder is the project's. A line that says nothing of the release leaves
// every value the release's: the placing of the files and the locked rules say
// why.
func givenBy(pinPath, folder string, pin model.Pin, book model.Book, day string) givenValues {
	changes, err := changesOf(pinPath, pin, book, day)
	if err != nil {
		return nil
	}
	return givenOf(folder, changes, day)
}

// givenOf are the values the lines changes give. A line past its review_by
// gives none, nor one with over, which is in the book already or no longer
// answers (booksAgree).
func givenOf(folder string, changes []project.Changed, day string) givenValues {
	var out givenValues
	for _, c := range changes {
		if len(c.Line.Over) > 0 || day != "" && c.Line.ReviewBy != "" && c.Line.ReviewBy < day {
			continue
		}
		folders := make([]string, len(c.Line.In))
		for i, in := range c.Line.In {
			folders[i] = path.Join(folder, in)
		}
		out = append(out, givenValue{tool: c.Tool, key: c.Key, value: c.Line.Value, folders: folders})
	}
	return out
}

// folderOr is dir, and the project's folder where dir names none.
func folderOr(dir, project string) string {
	if dir == "" {
		return project
	}
	return dir
}

// at is the value given to the entry key of tool for a config of folder.
func (g givenValues) at(tool, key, folder string) (any, bool) {
	for _, v := range g {
		if v.tool == tool && v.key == key && covers(v.folders, folder) {
			return v.value, true
		}
	}
	return nil, false
}

// binding is bd as a config of folder is held to it: a given value in the place
// of its value, or of its options where it has options and no value, as the
// built file holds it (asChanged).
func (g givenValues) binding(bd model.Binding, folder string) model.Binding {
	value, ok := g.at(bd.Tool, bd.Key, folder)
	if !ok {
		return bd
	}
	if options, object := value.(map[string]any); object && bd.Value == nil && bd.Options != nil {
		bd.Options = options
	} else {
		bd.Value = value
	}
	return bd
}

// book is b with each binding as a config of folder is held to it.
func (g givenValues) book(b model.Book, folder string) model.Book {
	if len(g) == 0 {
		return b
	}
	b.Rules = slices.Clone(b.Rules)
	for i := range b.Rules {
		bindings := slices.Clone(b.Rules[i].Bindings)
		for j := range bindings {
			bindings[j] = g.binding(bindings[j], folder)
		}
		b.Rules[i].Bindings = bindings
	}
	return b
}

// preset are es, the index's preset entries, as a config of folder is held to
// them.
func (g givenValues) preset(folder string, es []model.PresetEntry) []model.PresetEntry {
	if len(g) == 0 {
		return es
	}
	out := slices.Clone(es)
	for i := range out {
		out[i].Binding = g.binding(out[i].Binding, folder)
	}
	return out
}

// entries are es, the release's own of tool as its preset reads back, as a
// config of folder is held to them.
func (g givenValues) entries(tool, folder string, es []plugin.Entry) []plugin.Entry {
	if len(g) == 0 {
		return es
	}
	out := slices.Clone(es)
	for i, e := range out {
		value, ok := g.at(tool, e.Key, folder)
		if !ok {
			continue
		}
		v, err := link.Canon(value)
		switch {
		case err != nil: // the build of the placed files says it
		case e.Value == nil && e.Options != nil:
			out[i].Options = v
		default:
			out[i].Value = v
		}
	}
	return out
}
