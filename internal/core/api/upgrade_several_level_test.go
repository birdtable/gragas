package coreapi_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestALevelLineForOneRulebookLetsTheOtherMove: a line of level names one of
// the two rulebooks, in the project's pin or in a package's, and either of the
// two is upgraded. Risk: the line stops the upgrade of the rulebook it does not
// name.
func TestALevelLineForOneRulebookLetsTheOtherMove(t *testing.T) {
	t.Parallel()
	line := []map[string]any{{"for": "book:second", "is": "report"}}
	packaged := map[string]string{"pkg/.gragas/pin.json": `{"format":1,"level":[{"for":"book:second","is":"report"}]}` + "\n", "pkg/a.go": "package pkg\n"}
	for name, c := range map[string]struct {
		member string
		value  any
		more   map[string]string
		moves  int
	}{
		"the project's line, the first moves":  {"level", line, nil, 0},
		"the project's line, the second moves": {"level", line, nil, 1},
		"a package's line, the first moves":    {"", nil, packaged, 0},
		"a package's line, the second moves":   {"", nil, packaged, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			s.holds(t, c.member, c.value, c.more)
			book, from := followedBook(t), bookFrom
			if c.moves == 1 {
				book, from = secondBook(t), secondFrom
			}
			book.Identity.Version = "1.1.0"
			s.releases(t, from, "1.1.0", book)
			ch, r := s.upgrade(t, []string{"fixture-parent", "second"}[c.moves])
			if r != nil {
				t.Fatalf("refused: %s", said(r))
			}
			if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
			}
		})
	}
}
