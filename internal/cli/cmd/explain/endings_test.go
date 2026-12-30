package explain

import (
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

type ended struct {
	kit.Session
	ending kit.Ending
}

func (e *ended) Exit(int) error { return nil }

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

// TestExplainRefusesAnEmptyRulebookFolder: --try-rulebook given an empty path
// is a usage error, never a run by the pinned release.
//
// Risk: an unset variable, and the release read without a word. Planted: the
// empty path taken as no flag.
func TestExplainRefusesAnEmptyRulebookFolder(t *testing.T) {
	t.Parallel()
	s := &ended{}
	c := New(s)
	c.SetArgs([]string{"go.errors.1", "--try-rulebook", ""})
	if err := c.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.ending.Word != model.Usage || s.ending.What != kit.RulebookEmpty {
		t.Errorf("ended %+v, want the usage error", s.ending)
	}
}
