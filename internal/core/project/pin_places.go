package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/model"
)

// ReadPlaces reads what a project names about itself, as the file given to
// init holds it on one line: one object with the member places, held as the
// pin's member is. A member named twice is refused. No value is quoted.
func ReadPlaces(line []byte) (map[string]any, error) {
	rd := jsonl.NewReader(bytes.NewReader(line), jsonl.MaxLine(maxPinLine))
	var doc map[string]any
	if err := rd.Next(&doc); err != nil {
		if errors.Is(err, jsonl.ErrDuplicateName) {
			return nil, errors.New("names a member twice")
		}
		return nil, fmt.Errorf("is not one JSON object of at most %d bytes", maxPinLine)
	}
	var more map[string]any
	if err := rd.Next(&more); !errors.Is(err, io.EOF) {
		return nil, errors.New("holds more than one JSON object")
	}
	if _, has := doc["places"]; !has || len(doc) != 1 {
		return nil, errors.New("must hold the member places and no other, as the pin does")
	}
	places, err := pinReader{doc: doc}.places()
	if pe, ok := errors.AsType[*PinError](err); ok {
		return nil, errors.New(pe.Msg)
	}
	return places, err
}

// PinPlaces is the member places of a pin's bytes, nil where it has none, with
// nothing else of the pin judged: for a pin as another commit holds it.
func PinPlaces(data []byte) (map[string]any, error) {
	v, _, err := pinJSON(data)
	doc, ok := plainPin(v).(map[string]any)
	if err != nil || !ok {
		return nil, errors.New("does not read as a pin")
	}
	books, ok := doc["rulebooks"].([]any)
	if !ok || len(books) != 1 {
		return nil, errors.New("does not read as a pin")
	}
	entry, ok := books[0].(map[string]any)
	if !ok {
		return nil, errors.New("does not read as a pin")
	}
	places, err := pinReader{doc: entry}.places()
	if pe, ok := errors.AsType[*PinError](err); ok {
		return nil, errors.New(pe.Msg)
	}
	return places, err
}

// The bounds of the pin's places: what a project names is a handful of paths
// and words, held again wherever a preset is written from it.
const (
	maxPlaces     = 64
	maxPlaceItems = 128
	maxPlaceText  = 256
	// maxPlaceGroups is a set's bound: a table of libraries has a group for
	// each dependency.
	maxPlaceGroups = 1024
)

// places is the pin's member places, nil where it has none: by a place's id a
// list of texts, one bare text, or a list by each group's name. Whether the
// release knows the id, and which of the three forms and which characters its
// place takes, is judged where the release is read.
func (r pinReader) places() (map[string]any, error) {
	raw, has := r.doc["places"]
	if !has {
		return nil, nil
	}
	places, ok := raw.(map[string]any)
	if !ok || len(places) == 0 || len(places) > maxPlaces {
		return nil, r.refuse(r.at, "places must be an object of 1 to %d places by id, or be left out", maxPlaces)
	}
	for _, id := range sortedIDs(places) {
		if why := placeValueFault(places[id]); why != "" || textFault(id) != "" {
			if why == "" {
				why = "its id " + textFault(id)
			}
			return nil, r.refuse(r.at, "place %s: %s", memberWord(id), why)
		}
	}
	return places, nil
}

// placeValueFault is what is wrong with what one place holds; "" for nothing.
func placeValueFault(v any) string {
	groups, grouped := v.(map[string]any)
	if !grouped {
		return listFault(v)
	}
	if len(groups) == 0 || len(groups) > maxPlaceGroups {
		return "its groups are too many or none"
	}
	for _, name := range sortedIDs(groups) {
		if why := textFault(name); why != "" {
			return "a group's name " + why
		}
		if _, list := groups[name].([]any); !list {
			return "each group holds a list of texts"
		}
		if why := listFault(groups[name]); why != "" {
			return why
		}
	}
	return ""
}

// listFault is what is wrong with v as one text or a list of texts.
func listFault(v any) string {
	items, list := v.([]any)
	if !list {
		items = []any{v}
	}
	if len(items) == 0 || len(items) > maxPlaceItems {
		return "its list is empty or too long"
	}
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return "a value is no text"
		}
		if why := textFault(text); why != "" {
			return "a value " + why
		}
	}
	return ""
}

// textFault is what is wrong with one name or value of a place; "" for
// nothing. One that begins with an exclamation mark would turn a list of globs
// round. The text is never quoted.
func textFault(s string) string {
	switch {
	case s == "":
		return "is empty"
	case len(s) > maxPlaceText:
		return "is too long"
	case strings.HasPrefix(s, "!"):
		return "begins with an exclamation mark"
	case strings.ContainsFunc(s, model.Unshowable):
		return "holds a control character or one that no screen shows"
	}
	return ""
}

// sortedIDs are m's keys in byte order.
func sortedIDs(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
