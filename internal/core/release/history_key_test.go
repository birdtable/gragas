package release_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

func TestAHistoryLinesRepeatedKeyIsNotSaid(t *testing.T) {
	t.Parallel()
	c := release.ReadHistory([][]byte{[]byte(`{"a\nzorbquux":1,"a\nzorbquux":2}`)})
	if len(c.Skipped) != 1 {
		t.Fatalf("skipped %d lines", len(c.Skipped))
	}
	if got := c.Skipped[0].Why; strings.Contains(got, "zorbquux") || !strings.Contains(got, "at byte") {
		t.Errorf("said %q; want the place and no key", got)
	}
}
