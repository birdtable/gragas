package project

// What a project says where two of its rulebooks want one setting differently
// (spec S39): prefer, which rulebook goes first, and over on a line of change,
// the values the line was given for.

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// preferMember is the pin's member that says which rulebook goes first.
const preferMember = "prefer"

// overMember is the member of a line of change that holds what it answers.
const overMember = "over"

// prefer is the pin's prefer member: names of rulebooks the pin lists, none
// twice, the one that goes first before the others. nil when the pin has none.
func (r pinReader) prefer(top *ordered.Map, listed []string) ([]string, error) {
	raw, ok := top.Get(preferMember)
	if !ok {
		return nil, nil
	}
	at := top.KeyLine(preferMember)
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(at, "prefer must be a list, at least one name of a rulebook the pin lists, the one that goes first before the others")
	}
	out := make([]string, len(list))
	for i, v := range list {
		name, text := v.(string)
		switch {
		case !text || !slices.Contains(listed, name):
			return nil, r.refuse(at, "prefer %d must be the name of a rulebook the pin lists: %s", i+1, listOf(listed))
		case slices.Contains(out[:i], name):
			return nil, r.refuse(at, "prefer names %s twice", memberWord(name))
		}
		out[i] = name
	}
	return out, nil
}

// over is the over member of the line of change m: two or more of the pin's
// rulebooks listed, each once, with the value it had.
func (r pinReader) over(m *ordered.Map, listed []string) ([]model.PinOver, error) {
	raw, ok := m.Get(overMember)
	if !ok {
		return nil, nil
	}
	at := max(m.KeyLine(overMember), 1)
	shape := func() error {
		return r.refuse(at, "over must be a list, one object for each rulebook that differs, at least two, each with book, a rulebook the pin lists, and value, what it had: %s", listOf(listed))
	}
	list, ok := raw.([]any)
	if !ok || len(list) < 2 {
		return nil, shape()
	}
	out := make([]model.PinOver, len(list))
	for i, v := range list {
		o, object := v.(*ordered.Map)
		if !object || o.Len() != 2 {
			return nil, shape()
		}
		book, _ := o.Get("book")
		value, _ := o.Get("value")
		name, named := book.(string)
		out[i] = model.PinOver{Book: name, Value: changeValue(value)}
		twice := slices.ContainsFunc(out[:i], func(was model.PinOver) bool { return was.Book == name })
		if !named || !slices.Contains(listed, name) || twice || out[i].Value == nil {
			return nil, shape()
		}
	}
	return out, nil
}

// overTree is over as the pin holds it.
func overTree(over []model.PinOver) []any {
	out := make([]any, len(over))
	for i, o := range over {
		m := ordered.NewMap(0)
		m.Set("book", o.Book, 0)
		m.Set("value", orderedValue(o.Value), 0)
		out[i] = m
	}
	return out
}
