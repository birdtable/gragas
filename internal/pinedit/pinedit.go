// Package pinedit makes one change to the pin's text and leaves every byte the
// change does not need. It reads no file and knows no command.
//
// What it adds takes the line break, indent and spaces of the element or member
// before it. Where there is none, it takes the file's own indent and line ends.
// A list on one line stays on one line.
package pinedit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Judge is the pin's strict reader: nil where data is a pin it takes. It is
// asked of the text before a change and of the result.
type Judge func(data []byte) error

// defaultIndent is the indent of a file that shows none.
const defaultIndent = "  "

var (
	errNotJSON  = errors.New("the text is not one JSON value")
	errTwice    = errors.New("an object holds a name twice")
	errNoList   = errors.New("no list is there")
	errNoObject = errors.New("no object is there")
	errNoPlace  = errors.New("the list has no element at that place")
	errNoMember = errors.New("the object has no member of that name")
	errNotText  = errors.New("the name is not UTF-8 text")
)

// Append puts element, one JSON value, after the last one of the list at the
// JSON pointer list.
func Append(data []byte, list string, element []byte, judge Judge) ([]byte, error) {
	return change(data, judge, func(text []byte) ([]byte, error) {
		array, ok := containerAt(text, list, '[')
		if !ok {
			return nil, fmt.Errorf("%s: %w", list, errNoList)
		}
		added, err := valueOf(element)
		if err != nil {
			return nil, err
		}
		if n := len(array.items); n > 0 {
			return splice(text, array.items[n-1].end, 0, []byte(","), array.lead(text, n-1), added), nil
		}
		return splice(text, array.open+1, 0, firstIn(text, array.inside(text)), added), nil
	})
}

// Remove takes out the element at index at of the list.
func Remove(data []byte, list string, at int, judge Judge) ([]byte, error) {
	return change(data, judge, func(text []byte) ([]byte, error) {
		array, ok := containerAt(text, list, '[')
		if !ok {
			return nil, fmt.Errorf("%s: %w", list, errNoList)
		}
		if at < 0 || at >= len(array.items) {
			return nil, errNoPlace
		}
		return array.without(text, at), nil
	})
}

// Set gives the member name of the object at the JSON pointer object, "" for
// the whole text, the value. A member that is not there is put after the last.
func Set(data []byte, object, name string, value []byte, judge Judge) ([]byte, error) {
	return change(data, judge, func(text []byte) ([]byte, error) {
		// a name that is not text would be written as another one
		if strings.ToValidUTF8(name, "") != name {
			return nil, errNotText
		}
		obj, ok := containerAt(text, object, '{')
		if !ok {
			return nil, fmt.Errorf("%q: %w", object, errNoObject)
		}
		added, err := valueOf(value)
		if err != nil {
			return nil, err
		}
		if at := obj.member(name); at >= 0 {
			old := obj.items[at]
			return splice(text, old.value, old.end-old.value, added), nil
		}
		quoted, err := json.Marshal(name)
		if err != nil {
			return nil, fmt.Errorf("write the name: %w", err)
		}
		if n := len(obj.items); n > 0 {
			last := obj.items[n-1]
			return splice(text, last.end, 0, []byte(","), obj.lead(text, n-1), quoted, text[last.nameEnd:last.value], added), nil
		}
		return splice(text, obj.open+1, 0, firstIn(text, obj.inside(text)), quoted, []byte(":"), added), nil
	})
}

// Unset takes the member name out of the object.
func Unset(data []byte, object, name string, judge Judge) ([]byte, error) {
	return change(data, judge, func(text []byte) ([]byte, error) {
		obj, ok := containerAt(text, object, '{')
		if !ok {
			return nil, fmt.Errorf("%q: %w", object, errNoObject)
		}
		at := obj.member(name)
		if at < 0 {
			return nil, errNoMember
		}
		return obj.without(text, at), nil
	})
}

// change judges data, edits its text and judges the result. The edit is given
// one JSON value with no name twice, whatever the judge takes.
func change(data []byte, judge Judge, edit func([]byte) ([]byte, error)) ([]byte, error) {
	if err := judge(data); err != nil {
		return nil, fmt.Errorf("the text before the change: %w", err)
	}
	if err := single(data); err != nil {
		return nil, err
	}
	out, err := edit(data)
	if err != nil {
		return nil, err
	}
	if err := single(out); err != nil {
		return nil, fmt.Errorf("the text after the change: %w", err)
	}
	if err := judge(out); err != nil {
		return nil, fmt.Errorf("the text after the change: %w", err)
	}
	return out, nil
}

// splice is a copy of text with cut bytes at from replaced by parts.
func splice(text []byte, from, cut int, parts ...[]byte) []byte {
	return slices.Concat(text[:from], slices.Concat(parts...), text[from+cut:])
}

// valueOf is the JSON value of text, without the space around it.
func valueOf(text []byte) ([]byte, error) {
	v := bytes.TrimSpace(text)
	if !json.Valid(v) {
		return nil, fmt.Errorf("read the value: %w", errNotJSON)
	}
	return v, nil
}

// firstIn is the space in front of the first element or member of a list or
// object that holds inside alone: none where it is on one line, and else the
// line end of inside and one indent past the closing one.
func firstIn(text, inside []byte) []byte {
	_, indent, found := bytes.CutLast(inside, []byte("\n"))
	if !found {
		return nil
	}
	lineEnd := "\n"
	if bytes.Contains(inside, []byte("\r\n")) {
		lineEnd = "\r\n"
	}
	return []byte(lineEnd + string(indent) + indentOf(text))
}

// indentOf is one step of the file's indent: what stands before the first
// member of the whole text on its line.
func indentOf(text []byte) string {
	if root, ok := containerAt(text, "", '{'); ok && len(root.items) > 0 {
		before := root.lead(text, 0)
		if _, indent, found := bytes.CutLast(before, []byte("\n")); found {
			return string(indent)
		}
	}
	return defaultIndent
}
