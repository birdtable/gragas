package project

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// plainPin is v as the judge of a member's value reads it: an object is a map
// and every number a float64.
func plainPin(v any) any {
	switch x := v.(type) {
	case *ordered.Map:
		out := make(map[string]any, x.Len())
		for _, k := range x.Keys() {
			out[k] = plainPin(x.Val(k))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, el := range x {
			out[i] = plainPin(el)
		}
		return out
	case int64:
		return float64(x)
	}
	return v
}

// pinTree is p as the pin holds it: format, the one rulebook's entry, then the
// project's tags. A member p leaves empty is left out.
func pinTree(p model.Pin) *ordered.Map {
	entry := ordered.NewMap(0)
	entry.Set("name", p.Rulebook, 0)
	if p.Version != "" {
		entry.Set("version", p.Version, 0)
	}
	entry.Set("source", p.Source, 0)
	if len(p.Publishers) > 0 {
		entry.Set("publishers", texts(p.Publishers), 0)
	}
	if p.Places != nil {
		entry.Set("places", orderedValue(p.Places), 0)
	}
	format := p.Format
	if format == 0 {
		format = PinFormat
	}
	out := ordered.NewMap(0)
	out.Set("format", int64(format), 0)
	out.Set("rulebooks", []any{entry}, 0)
	out.Set("tags", texts(p.Tags), 0)
	return out
}

func texts(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// orderedValue is a place's value, or all of them, with each object's members
// in byte order: the order of one that is new to the file.
func orderedValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := ordered.NewMap(0)
		names := make([]string, 0, len(x))
		for k := range x {
			names = append(names, k)
		}
		slices.Sort(names)
		for _, k := range names {
			out.Set(k, orderedValue(x[k]), 0)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, el := range x {
			out[i] = orderedValue(el)
		}
		return out
	case []string:
		return texts(x)
	}
	return v
}

// keptOrder is next with the members of each object in the order was has them,
// and a member new to it at the end of its object.
func keptOrder(was, next any) any {
	switch n := next.(type) {
	case *ordered.Map:
		w, ok := was.(*ordered.Map)
		if !ok {
			return n
		}
		out := ordered.NewMap(0)
		for _, k := range w.Keys() {
			if v, has := n.Get(k); has {
				out.Set(k, keptOrder(w.Val(k), v), 0)
			}
		}
		for _, k := range n.Keys() {
			if _, has := w.Get(k); !has {
				out.Set(k, n.Val(k), 0)
			}
		}
		return out
	case []any:
		w, ok := was.([]any)
		if !ok || len(w) != len(n) {
			return n
		}
		out := make([]any, len(n))
		for i := range n {
			out[i] = keptOrder(w[i], n[i])
		}
		return out
	}
	return next
}

// pinText is a pin's file: indented by two spaces, a newline at its end.
func pinText(v any) string { return ordered.JSON(v, 2) + "\n" }

// boundedPin is data, the text of a pin to write, held to the length a pin is read
// at: every pin gragas writes passes here.
func boundedPin(data []byte) ([]byte, error) {
	if len(data) > maxPinLine {
		return nil, fmt.Errorf("the pin would be %d bytes long as it is written, and a pin is at most %d bytes", len(data), maxPinLine)
	}
	return data, nil
}

// RewritePin is the file was with the values of p: members in was's order at
// every depth, and was's own bytes where no value changes. Where was does not
// read, it is RenderPin's. A pin longer than one is read is an error (boundedPin).
func RewritePin(was []byte, p model.Pin) ([]byte, error) {
	old, _, err := ordered.ParseJSON(was)
	if err != nil {
		return RenderPin(p)
	}
	next := keptOrder(old, pinTree(p))
	if pinText(next) == pinText(old) {
		return boundedPin(was)
	}
	return boundedPin([]byte(pinText(next)))
}
