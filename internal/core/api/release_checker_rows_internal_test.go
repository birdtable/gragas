package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestRowsThatAreNotTheJudgedRecordsAreRefused: a row with no record of its
// name and digest, and a record with no row, each end the release.
func TestRowsThatAreNotTheJudgedRecordsAreRefused(t *testing.T) {
	t.Parallel()
	one := []model.CheckerRecord{{Name: "one", Digest: "a"}}
	two := append([]model.CheckerRecord{{Name: "two", Digest: "b"}}, one...)
	if err := heldToReviewed(one, one); err != nil {
		t.Fatalf("control: rows equal to the records are refused: %v", err)
	}
	for name, c := range map[string]struct{ rows, judged []model.CheckerRecord }{
		"a row with no record": {two, one},
		"a record with no row": {one, two},
		"another digest":       {[]model.CheckerRecord{{Name: "one", Digest: "b"}}, one},
	} {
		if err := heldToReviewed(c.rows, c.judged); err == nil || !strings.Contains(err.Error(), "changed while the release read them") {
			t.Errorf("%s: %v; want it refused", name, err)
		}
	}
}
