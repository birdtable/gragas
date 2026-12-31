package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARowOfBasesByHandDoesNotSayTheBaseWasJudged: a run says the base's rules
// were not judged unless the layers hold the base as the book names it.
// Risk: one line written by hand silences it.
func TestARowOfBasesByHandDoesNotSayTheBaseWasJudged(t *testing.T) {
	t.Parallel()
	at := model.Base{Name: "company", Version: "1.0.0", Fingerprint: "t2:a"}
	other := model.Base{Name: "company", Version: "0.9.0", Fingerprint: "t2:a"}
	show := func(s string) string { return s }
	for _, row := range []struct {
		name  string
		bases []model.Base
		says  int
	}{
		{"no layer", nil, 1},
		{"another release of it by hand", []model.Base{other}, 1},
		{"composed over it", []model.Base{other, at}, 0},
	} {
		if got := uncomposedBase(model.RulebookIdentity{Base: &at, Bases: row.bases}, show); len(got) != row.says {
			t.Errorf("%s: %d rows, want %d: %v", row.name, len(got), row.says, got)
		}
	}
}
