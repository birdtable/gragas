package format

import (
	"strings"
	"testing"
)

func TestAChainLinesRepeatedKeyIsNotSaid(t *testing.T) {
	t.Parallel()
	_, _, err := nextInChain(HistoryFile, []byte(`{"a\nzorbquux":1,"a\nzorbquux":2}`))
	if err == nil {
		t.Fatal("chained")
	}
	if got := err.Error(); strings.Contains(got, "zorbquux") || !strings.Contains(got, "at byte") {
		t.Errorf("said %q; want the place and no key", got)
	}
}
