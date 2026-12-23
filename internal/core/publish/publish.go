// Package publish is the context of the docs export and the docs profiles.
package publish

import (
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// Finding is one thing wrong with a profile.
type Finding = model.Finding

// lineOfKey is the line of the key k of m, else the line of m.
func lineOfKey(m *ordered.Map, k string) int {
	if l := m.KeyLine(k); l > 0 {
		return l
	}
	return m.Line
}

// syntaxLine is the line a syntax error names ("line 3: ..."), 0 when it names
// none.
func syntaxLine(err error) int {
	_, rest, ok := strings.Cut(detail(err), "line ")
	if !ok {
		return 0
	}
	var n int
	if _, e := fmt.Sscanf(rest, "%d", &n); e != nil {
		return 0
	}
	return n
}

func detail(err error) string {
	if se, ok := errors.AsType[*ordered.SyntaxError](err); ok {
		return se.Said(saidWord)
	}
	return err.Error()
}

// saidWord is a word of a file as a refusal writes it out: the word, but for
// one model.SecretFault refuses, which is not shown.
func saidWord(word string) string {
	if model.SecretFault(word) != "" {
		return "(not shown: it may hold a login)"
	}
	return word
}
