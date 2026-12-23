package coreapi

// The event a harness hands its hook: one JSON document on standard input,
// from which one string is taken, the path of the file, and the document an
// answer goes back in. No value of the event is ever put in an error: what is
// being written may hold a secret.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// MaxHookEvent is the most an event holds: the bound is that of a written
// file, whose whole text an event of a write carries.
const MaxHookEvent = 32 << 20

// The bounds of a key and of the path read at one.
const (
	maxKeyNames = 8
	maxKeyName  = 64
	maxHookPath = 32 << 10
)

// ErrHookOutside is what HookPath answers for a file outside the working
// folder: there is nothing to say about it.
var ErrHookOutside = errors.New("the file is outside the working folder")

// HookKey reads a key as typed for flag: member names joined by dots. It is
// not a JSON pointer, which starts with a slash and which a shell on Windows
// rewrites as a path.
func HookKey(flag, key string) ([]string, error) {
	names := strings.Split(key, ".")
	ok := len(names) <= maxKeyNames
	for _, n := range names {
		ok = ok && len(n) >= 1 && len(n) <= maxKeyName && strings.IndexFunc(n, notKeyRune) < 0
	}
	// a key that starts with - is a flag whose key was left out
	if strings.HasPrefix(key, "-") {
		ok = false
	}
	if !ok {
		return nil, &model.QueryUsage{Msg: fmt.Sprintf("%s takes a key: 1 to %d names joined by dots, each 1 to %d of letters, digits, _ and -, the first not -", flag, maxKeyNames, maxKeyName)}
	}
	return names, nil
}

func notKeyRune(r rune) bool {
	return r != '_' && r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
}

// HookPath is the path at key of the event, from the working folder here: an
// absolute one is made relative to it by the files port, and a relative one is
// taken as it is. An error names the key and never what was there.
func HookPath(p port.Ports, here model.Root, key []string, event []byte) (string, error) {
	if len(event) > MaxHookEvent {
		return "", fmt.Errorf("the event on standard input is over %d bytes", MaxHookEvent)
	}
	at := strings.Join(key, ".")
	found, err := hookString(event, key)
	if err != nil {
		return "", fmt.Errorf("the event on standard input %w at %s", err, at)
	}
	if found == "" || len(found) > maxHookPath {
		return "", fmt.Errorf("the event on standard input holds no path of 1 to %d bytes at %s", maxHookPath, at)
	}
	if p.FileNames.Absolute(found) {
		rel, err := p.Tree.Written(here, found)
		switch {
		case errors.Is(err, port.ErrOutside):
			return "", ErrHookOutside
		case err != nil:
			return "", fmt.Errorf("the path at %s of the event could not be placed in the working folder", at)
		}
		found = rel
	}
	if _, err := queryPaths([]string{found}, "", ""); err != nil {
		return "", fmt.Errorf("the path at %s of the event cannot be asked about", at)
	}
	return found, nil
}

// hookString is the string at the key names of the one JSON document event
// holds. Each name on the way is in its object once.
func hookString(event []byte, names []string) (string, error) {
	if !json.Valid(event) {
		return "", errors.New("is not one JSON document: nothing is read")
	}
	at := json.RawMessage(event)
	for _, name := range names {
		var err error
		if at, err = member(at, name); err != nil {
			return "", err
		}
	}
	var s string
	if len(at) == 0 || at[0] != '"' || json.Unmarshal(at, &s) != nil {
		return "", errors.New("holds no string")
	}
	return s, nil
}

// member is the value of name in the object doc.
func member(doc json.RawMessage, name string) (json.RawMessage, error) {
	missing := errors.New("has no member")
	dec := json.NewDecoder(bytes.NewReader(doc))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, missing
	}
	var found json.RawMessage
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, missing
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, missing
		}
		if key != name {
			continue
		}
		if found != nil {
			return nil, errors.New("has a member twice")
		}
		found = value
	}
	if found == nil {
		return nil, missing
	}
	return found, nil
}

// HookAnswer is the one document an answer goes back in: text at the key at,
// and each constant at its own. Two that would stand in one place are a wrong
// line.
func HookAnswer(at []string, with []model.HookWord, text string) (map[string]any, error) {
	doc := map[string]any{}
	for _, w := range append([]model.HookWord{{At: at, Word: text}}, with...) {
		in := doc
		for i, name := range w.At {
			held, taken := in[name]
			if i == len(w.At)-1 {
				if taken {
					return nil, sameKey(w.At)
				}
				in[name] = w.Word
				break
			}
			if !taken {
				held = map[string]any{}
				in[name] = held
			}
			next, ok := held.(map[string]any)
			if !ok {
				return nil, sameKey(w.At)
			}
			in = next
		}
	}
	return doc, nil
}

func sameKey(at []string) error {
	return &model.QueryUsage{Msg: "two words of the line set the answer at " + strings.Join(at, ".")}
}
