package journeys

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// The removal of a build's folder, with a stand-in for the removal itself: a short hold passes, a lasting one is
// returned, and each refusal is one line with its error.
func TestTheRemovalOfABuildIsTriedAgainAndThenRed(t *testing.T) {
	t.Parallel()
	held := errors.New("held by a stand-in")
	for _, c := range []struct {
		name     string
		refusals int
		wait     time.Duration
		want     error
	}{
		{name: "a short hold", refusals: 2, wait: time.Minute},
		{name: "a lasting hold", refusals: 1 << 30, wait: 20 * time.Millisecond, want: held},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tries := 0
			var out strings.Builder
			err := removeBuilt("a-folder", func(string) error {
				if tries++; tries <= c.refusals {
					return held
				}
				return nil
			}, c.wait, time.Millisecond, &out)
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			refused := min(tries, c.refusals)
			if lines := strings.Count(out.String(), held.Error()+"\n"); lines != refused || refused == 0 {
				t.Errorf("%d lines for %d refusals:\n%s", lines, refused, out.String())
			}
		})
	}
}
