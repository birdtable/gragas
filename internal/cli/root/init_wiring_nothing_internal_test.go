package root

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestNothingIsSaidToBeAddedWhereTheProjectIsNotServed. Risk: an init that
// writes nothing still says which lines to add.
func TestNothingIsSaidToBeAddedWhereTheProjectIsNotServed(t *testing.T) {
	t.Parallel()
	for _, none := range []bool{true, false} {
		s := &session{below: &belowPlan{wiring: func() model.ProjectWiring { return model.ProjectWiring{} }, mask: func(v string) string { return v },
			none: func() bool { return none }}}
		if got := s.belowLines(); (len(got) == 0) != none {
			t.Errorf("nothing to add %v: %q", none, got)
		}
	}
}
