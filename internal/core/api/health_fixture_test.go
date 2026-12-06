package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/release"
)

// TestTheFixtureOf120HasTheHealthItsGoldenHolds computes the seven numbers of
// the base fixture rulebook at its 1.2.0 release from what the bundle's
// assembly holds (the book, its history, the proof grid, the coverage, the
// standing and the attention list as of the release date) and keeps them as a
// golden a person reads. The release date is the bundle's own, never a clock's.
// The golden is written from CI's diff, never by hand; the fixture holds no
// book at 1.0.0 or 1.1.0, so no golden of those two exists yet.
func TestTheFixtureOf120HasTheHealthItsGoldenHolds(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "health/repo", true)
	date := b.Release.Date
	truth := release.HealthTruth{Coverage: b.Coverage, Attention: lifecycle.Attend(b.Book, b.Held, date)}
	h := release.HealthOf(truth, b.Grid, b.Book, b.Book.History, date)

	var out strings.Builder
	fmt.Fprintf(&out, "health of the fixture at %s\n", b.Release.Version)
	for _, s := range h.Sets {
		fmt.Fprintf(&out, "set %s resolved=%t no-rules=%t\n", s.Label, s.Resolved, s.NoRules)
		for _, n := range s.Numbers {
			switch {
			case n.Value == nil:
				fmt.Fprintf(&out, "%s\tnull\t%s\n", n.Name, n.Reason)
			case n.Den > 0:
				fmt.Fprintf(&out, "%s\t%v\t%d/%d\n", n.Name, *n.Value, n.Num, n.Den)
			default:
				fmt.Fprintf(&out, "%s\t%v\n", n.Name, *n.Value)
			}
		}
	}
	configtest.Golden(t, "health-fixture-1.2.0.golden", []byte(out.String()))
}
