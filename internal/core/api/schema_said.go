package coreapi

import (
	"fmt"
	"sync"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// SaidSchema is s with every word a check of it says of a document said as a
// member of an answer is: the caller's say first, then each login hidden and
// each name of the list at namesFile masked in what that gives. A list that
// cannot be read hides every word. No schema is none.
func SaidSchema(s port.Schema, owned port.Owned, namesFile string) port.Schema {
	if s == nil {
		return nil
	}
	m := &saidSchema{inner: s, mask: sync.OnceValue(func() func(string) string {
		names, _, unread := readBookNames(owned, namesFile)
		if unread != nil {
			return func(string) string { return format.MaskedName }
		}
		return memberSay(names)
	})}
	if p, ok := s.(parsedSchema); ok {
		return &saidParsedSchema{saidSchema: m, parsed: p}
	}
	return m
}

// parsedSchema is a Schema that can take a parsed document.
type parsedSchema interface {
	CheckParsed(name string, doc any, say func(string) string) []model.Problem
}

// saidSchema is a Schema under a names list, read at the first word said.
type saidSchema struct {
	inner port.Schema
	mask  func() func(string) string
}

// Say is word with no say of a caller.
func (s *saidSchema) Say(word string) string { return s.mask()(word) }

// after is the say the schema beneath is given: say's, where there is one, and
// the names list's on that.
func (s *saidSchema) after(say func(string) string) func(string) string {
	return func(word string) string {
		if say != nil {
			word = say(word)
		}
		return s.Say(word)
	}
}

// A problem of the inner check can quote the YAML reader: a caller handing raw
// bytes would have them said by it. The error it returns may quote raw text too,
// and holds only since callers hand on a document written out again.
func (s *saidSchema) Check(name string, doc []byte, say func(string) string) ([]model.Problem, error) {
	found, err := s.inner.Check(name, doc, s.after(say))
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return found, nil
}

// saidParsedSchema is a saidSchema over a Schema that takes a parsed document.
type saidParsedSchema struct {
	*saidSchema
	parsed parsedSchema
}

func (s *saidParsedSchema) CheckParsed(name string, doc any, say func(string) string) []model.Problem {
	return s.parsed.CheckParsed(name, doc, s.after(say))
}
