package explain

import (
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

type ended struct {
	kit.Session
	ending kit.Ending
}

func (e *ended) End(end kit.Ending) int {
	e.ending = end
	return 0
}

// TestAReadThePluginsEndedNamesTheLineThatMendsIt: a rulebook's explain and a
// project's both end on the plugins' next line, not on one about the engine.
func TestAReadThePluginsEndedNamesTheLineThatMendsIt(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(kit.Session, error) int{"a rulebook": refused, "a project": projectRefused} {
		s := &ended{}
		end(s, &coreapi.UnservedTools{Tools: []string{"lint-a"}})
		if s.ending.Next != "gragas plugin add <folder>" {
			t.Errorf("%s: %+v, want the plugins' next line", name, s.ending)
		}
	}
}
