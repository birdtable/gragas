package project

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pinedit"
)

// RewritePin is the file was with the values of p, each change spliced into
// was's own bytes: what p does not change stays, and so does a member of the
// file or of the rulebook's entry that this writer does not write. Where was
// is empty it is RenderPin's, and one PinWritable refuses is not written.
func RewritePin(was []byte, p model.Pin) ([]byte, error) {
	if len(bytes.TrimSpace(was)) == 0 {
		return RenderPin(p)
	}
	if err := PinWritable("pin.json", was); err != nil {
		return nil, err
	}
	old, _, err := ordered.ParseJSON(was)
	if err != nil {
		return nil, fmt.Errorf("read the pin: %w", err)
	}
	o, ok := old.(*ordered.Map)
	if !ok {
		return nil, errors.New("write the pin: it is not a JSON object")
	}
	w := pinWrite{data: was}
	if err := w.object("", 1, o, pinTree(p)); err != nil {
		return nil, fmt.Errorf("write the pin: %w", err)
	}
	return pinFits(w.data)
}

// pinWrite is the pin as the changes made so far leave it.
type pinWrite struct{ data []byte }

// readsAsJSON is all pinedit asks of the text here: the pin's reader is the
// caller's to ask.
func readsAsJSON(data []byte) error {
	_, _, err := ordered.ParseJSON(data)
	if err != nil {
		return fmt.Errorf("read the pin: %w", err)
	}
	return nil
}

// kept says that a member of the object at pointer which next does not hold
// stays: the file's and an entry's, unless it is one the entry may leave out.
func kept(pointer, name string) bool {
	switch pointer {
	case "":
		return true
	case "/rulebooks/0":
		return !slices.Contains(declaredKeys(), name)
	}
	return false
}

// object makes the object at pointer, whose members stand depth indents in,
// hold what next holds.
func (w *pinWrite) object(pointer string, depth int, was, next *ordered.Map) error {
	for _, k := range was.Keys() {
		if _, ok := next.Get(k); ok || kept(pointer, k) {
			continue
		}
		data, err := pinedit.Unset(w.data, pointer, k, readsAsJSON)
		if err != nil {
			return fmt.Errorf("take %s out: %w", k, err)
		}
		w.data = data
	}
	for _, k := range next.Keys() {
		v := next.Val(k)
		at := pointer + "/" + strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
		if old, ok := was.Get(k); ok {
			done, err := w.within(at, depth+1, old, v)
			if err != nil {
				return err
			}
			if done {
				continue
			}
		}
		data, err := pinedit.Set(w.data, pointer, k, w.written(v, depth, onOneLine(was)), readsAsJSON)
		if err != nil {
			return fmt.Errorf("set %s: %w", k, err)
		}
		w.data = data
	}
	return nil
}

// within changes the value at pointer inside itself where it can, and says
// whether it now is next: two objects member by member, two lists as list does.
func (w *pinWrite) within(pointer string, depth int, was, next any) (bool, error) {
	if pinText(was) == pinText(next) {
		return true, nil
	}
	switch n := next.(type) {
	case *ordered.Map:
		if o, ok := was.(*ordered.Map); ok {
			return true, w.object(pointer, depth, o, n)
		}
	case []any:
		if o, ok := was.([]any); ok {
			return w.list(pointer, depth, o, n)
		}
	}
	return false, nil
}

// list changes the list at pointer where it can: as many objects element by
// element, a list that gained elements at its end.
func (w *pinWrite) list(pointer string, depth int, was, next []any) (bool, error) {
	if len(next) > len(was) {
		if pinText(next[:len(was)]) != pinText(was) {
			return false, nil
		}
		for _, el := range next[len(was):] {
			data, err := pinedit.Append(w.data, pointer, w.written(el, depth, false), readsAsJSON)
			if err != nil {
				return false, fmt.Errorf("append to %s: %w", pointer, err)
			}
			w.data = data
		}
		return true, nil
	}
	if len(next) < len(was) {
		return false, nil
	}
	for i := range next {
		m, isMap := next[i].(*ordered.Map)
		old, wasMap := was[i].(*ordered.Map)
		if !isMap || !wasMap {
			return false, nil
		}
		if err := w.object(pointer+"/"+strconv.Itoa(i), depth+1, old, m); err != nil {
			return false, err
		}
	}
	return true, nil
}

// onOneLine says each member of m stands on the line m opens on.
func onOneLine(m *ordered.Map) bool {
	return !slices.ContainsFunc(m.Keys(), func(k string) bool { return m.KeyLine(k) != m.Line })
}

// written is the text of v as a member depth indents in: on one line where its
// object or the file is on one line.
func (w *pinWrite) written(v any, depth int, inLine bool) []byte {
	indent := strings.Repeat("  ", depth)
	if inLine || !strings.Contains(strings.TrimSpace(string(w.data)), "\n") {
		return []byte(ordered.JSON(v, -1))
	}
	return []byte(strings.ReplaceAll(ordered.JSON(v, 2), "\n", "\n"+indent))
}
