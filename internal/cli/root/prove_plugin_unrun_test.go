package root

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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
		err := fmt.Errorf("prove go.style.1: %w", fmt.Errorf("the plugin demo-plugin 1.1.1 could not be opened: %w: %w, %w", why, port.ErrNotCompiled, coreapi.ErrNotReady))
		if e := (&session{}).notProved(err); e.word != model.NotReady || !strings.Contains(e.what, "demo-plugin 1.1.1") || e.next != next {
			t.Errorf("%v ended %+v; want not ready on %s", why, e, next)
		}
	}
}
