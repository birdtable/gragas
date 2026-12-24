package root

import (
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestBindTakesRungZero: rung 0 is a rung, so a line that gives it is not a
// usage error. Planted failure: the flag's value read for whether it was given.
func TestBindTakesRungZero(t *testing.T) {
	t.Parallel()
	j := newJournal(t, nil, "bind", "go.style.1", "lint", "x", "--rung", "0", "--run-point", "commit")
	if code := j.run(); code == exit.Usage {
		t.Errorf("exit %d:\n%s", code, j.told()+sayOf(j))
	}
}
