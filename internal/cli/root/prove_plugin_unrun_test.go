package root

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestProveOverAPluginNotRunEndsNotReady: a plugin whose module did not compile
// at its first call ends the proof not ready in the host's own words, on the
// plugin list where the module is refused and not otherwise.
func TestProveOverAPluginNotRunEndsNotReady(t *testing.T) {
	t.Parallel()
	for why, next := range map[error]string{
		port.ErrModule: "gragas plugin list",
		errors.New("over the time limit while compiling"): "gragas version",
		errors.New("the system refused the compiler"):     "gragas version",
	} {
		err := fmt.Errorf("prove go.style.1: %w", unrun(t, why))
		if e := (&session{}).notProved(err); e.word != model.NotReady || !strings.Contains(e.what, "standin 1.0.0") || e.next != next {
			t.Errorf("%v ended %+v; want not ready on %s", why, e, next)
		}
	}
}

// unrun is the error of a binding's build over a plugin whose module did not
// compile for why.
func unrun(t *testing.T, why error) error {
	t.Helper()
	w, root := porttest.UnrunBook(t, why)
	_, _, err := coreapi.BindEntries(w.Ports(), coreapi.ProjectAsk{}, root)(context.Background(), model.Binding{Tool: "lint-a", Key: "known"}, false)
	return err
}
