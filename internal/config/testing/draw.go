package configtest

import "math/rand/v2"

// Draw is the seeded draw a property test makes: math/rand/v2's PCG from the
// seed, so the same seed gives the same draws on every system and a failure
// can name its seed. It is not a source of secrets and stands in for no
// random source a secret is drawn from. It is the one home of a test's
// seeded draw, so gosec's G404, which no exclusion narrows (supply.scans.3),
// is answered once, here, and not at each caller.
type Draw struct{ r *rand.Rand }

// NewDraw is the draw that starts from seed.
func NewDraw(seed uint64) *Draw {
	return &Draw{r: rand.New(rand.NewPCG(seed, 0))} //nolint:gosec // a seeded draw in a test makes no secret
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

// Shuffle puts n things in a drawn order, swapping them by swap.
func (d *Draw) Shuffle(n int, swap func(i, j int)) { d.r.Shuffle(n, swap) }
