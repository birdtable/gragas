package pinedit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// space is what JSON takes between two tokens.
const space = " \t\r\n"

// container is where a list or an object stands in the text: its brackets and
// what it holds.
type container struct {
	open, close int
	items       []item
}

// item is where an element or a member stands: start is its first byte, the
// name's for a member; nameEnd is past the name; value is the value's first
// byte and end is past it. An element has no name.
type item struct {
	name                       string
	start, nameEnd, value, end int
}

// containerAt is the list ('[') or object ('{') at the JSON pointer in text,
// which is valid JSON.
func containerAt(text []byte, pointer string, kind byte) (container, bool) {
	at := len(text) - len(bytes.TrimLeft(text, space))
	steps := strings.Split(pointer, "/")
	if steps[0] != "" {
		return container{}, false
	}
	for _, step := range steps[1:] {
		c, ok := scan(text, at)
		if !ok {
			return container{}, false
		}
		i := c.find(text, strings.ReplaceAll(strings.ReplaceAll(step, "~1", "/"), "~0", "~"))
		if i < 0 {
			return container{}, false
		}
		at = c.items[i].value
	}
	if text[at] != kind {
		return container{}, false
	}
	return scan(text, at)
}

// scan reads the list or object that opens at from.
func scan(text []byte, from int) (container, bool) {
	if text[from] != '[' && text[from] != '{' {
		return container{}, false
	}
	decoder := json.NewDecoder(bytes.NewReader(text[from:]))
	if _, err := decoder.Token(); err != nil {
		return container{}, false
	}
	c := container{open: from}
	past := func() int { return from + int(decoder.InputOffset()) }
	next := func(at int) int { return len(text) - len(bytes.TrimLeft(text[at:], space+",:")) }
	for decoder.More() {
		var it item
		it.start = next(past())
		if text[from] == '{' {
			token, err := decoder.Token()
			name, ok := token.(string)
			if err != nil || !ok {
				return container{}, false
			}
			it.name, it.nameEnd = name, past()
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return container{}, false
		}
		it.end = past()
		it.value = it.end - len(value)
		c.items = append(c.items, it)
	}
	if _, err := decoder.Token(); err != nil {
		return container{}, false
	}
	c.close = past() - 1
	return c, true
}

// find is the index of the item a pointer's step names, or -1.
func (c container) find(text []byte, step string) int {
	if text[c.open] == '{' {
		return c.member(step)
	}
	i, err := strconv.Atoi(step)
	if err != nil || i < 0 || i >= len(c.items) {
		return -1
	}
	return i
}

// member is the index of the member of that name, or -1.
func (c container) member(name string) int {
	return slices.IndexFunc(c.items, func(i item) bool { return i.name == name })
}

// lead is the space in front of the item at index i: after the bracket or the
// comma before it.
func (c container) lead(text []byte, i int) []byte {
	before := text[c.open+1 : c.items[i].start]
	if i > 0 {
		before = text[c.items[i-1].end:c.items[i].start]
		before = before[bytes.IndexByte(before, ',')+1:]
	}
	return before
}

// inside is what stands between the brackets.
func (c container) inside(text []byte) []byte { return text[c.open+1 : c.close] }

// without is text with the item at index at taken out. The next takes the
// space in front of a first one, and a new last one has no comma after it. An
// only one goes with the space in front of it.
func (c container) without(text []byte, at int) []byte {
	from, to := c.open+1, c.items[at].end
	switch {
	case at > 0:
		from = c.items[at-1].end
	case len(c.items) > 1:
		from, to = c.items[0].start, c.items[1].start
	}
	return splice(text, from, to-from)
}

// single refuses data that is not one JSON value, or in which an object holds a
// name twice. The decoder takes such a name, and no offset is then sure.
func single(data []byte) error {
	if !json.Valid(data) {
		return errNotJSON
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	// names are those of each open object, nil for an open list; key says
	// that the next string of the innermost object is a name
	var names []map[string]bool
	key := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the text: %w", err)
		}
		switch token {
		case json.Delim('{'):
			names, key = append(names, map[string]bool{}), true
			continue
		case json.Delim('['):
			names, key = append(names, nil), false
			continue
		case json.Delim('}'), json.Delim(']'):
			names = names[:len(names)-1]
		default:
			if name, ok := token.(string); ok && key {
				if names[len(names)-1][name] {
					return errTwice
				}
				names[len(names)-1][name], key = true, false
				continue
			}
		}
		key = len(names) > 0 && names[len(names)-1] != nil
	}
}
