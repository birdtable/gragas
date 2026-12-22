package configtest

import "math/rand/v2"

// Draw is the seeded draw a property test makes: the standard library's PCG,
// whose sequence its documentation fixes, so the same seed gives the same
// draws on every system and a failure can name its seed. It is not a source of
// secrets and stands in for no random source a secret is drawn from. No test
// takes math/rand itself: this is the one place that does.
type Draw struct{ r *rand.Rand }

// NewDraw is the draw that starts from seed.
func NewDraw(seed uint64) *Draw {
	return &Draw{r: rand.New(rand.NewPCG(seed, 0))} //nolint:gosec // G404: a test's replayable draw, never a secret.
}

// Uint64 is the next draw of the sequence.
func (d *Draw) Uint64() uint64 { return d.r.Uint64() }

// IntN is a draw in [0, n) for n of at least 1, and 0 for any smaller n.
func (d *Draw) IntN(n int) int {
	if n < 1 {
		return 0
	}
	return d.r.IntN(n)
}

// Shuffle puts n things in a drawn order, swapping them by swap, as
// Fisher and Yates do.
func (d *Draw) Shuffle(n int, swap func(i, j int)) {
	if n > 1 {
		d.r.Shuffle(n, swap)
	}
}
