package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// An id of a private rulebook moved by hand to a rule of another rulebook with
// another statement: held back, the two statements read alike, and check must
// still say the id names another rule.
func TestCheckTellsAPrivateRuleFromAnotherUnderOneID(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	seedsBookQueries(s.w)
	s.w.ReadTables(coreapi.LoadQueries())
	// both releases are tables, which keep where a rule was born: only that and
	// the statement differ
	release := func(version, born, statement string) {
		book := secondBook(t)
		book.Identity.Private, book.Identity.Version = true, version
		book.Identity.Governance, book.Identity.Licences = statedBook().Identity.Governance, statedBook().Identity.Licences
		on := model.Base{Name: born, Version: "2.0.0", Source: "acme/" + born, Fingerprint: model.Digest("t2:" + strings.Repeat("0", 64))}
		book.Identity.Base, book.Identity.Bases = &on, []model.Base{on}
		book.Rules = slices.Clone(book.Rules)
		book.Rules[1].From, book.Rules[1].Statement = born, statement
		s.w.SeedAnnotatedRelease(secondFrom, "v"+version, book.Identity.Name, porttest.BookFiles(book))
		s.moved(t, "second")
	}
	release("1.1.0", "company", "One statement.")
	was := s.files(t)
	release("1.2.0", "wider", "Another statement.")
	s.holds(t, "level", []map[string]string{{"for": "rule:second:std.errors.2", "is": "report"}}, nil)
	got := s.sinceBase(t, was)
	if found := ofKind(got, model.GateUpgradeOwed); !slices.ContainsFunc(found, func(f model.GateFinding) bool {
		return strings.Contains(f.Msg, "another rule than in the release of the merge base")
	}) {
		t.Errorf("findings %+v say no other rule; not checked %q", found, messages(got))
	}
}
