package root

import (
	"path/filepath"
	"strings"
	"testing"

	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/spf13/cobra"
)

// TestThePlacesFileIsReadUpToItsCap: a places file of just its bound is read,
// spaces and all, and one byte more is refused. Risk: a file without end is
// read whole.
//
// boundary: maxPlacesFile
func TestThePlacesFileIsReadUpToItsCap(t *testing.T) {
	t.Parallel()
	const places = `{"places":{"v":["a"]}}`
	sized := func(n int) string { return places + strings.Repeat(" ", n-len(places)) }
	w := porttest.NewWorld(t)
	// the folder as the run asks for it, which is as this system spells it
	w.Seed(filepath.Dir("/made/at"), map[string]string{"at": sized(maxPlacesFile), "over": sized(maxPlacesFile + 1)})
	s := &session{p: Process{World: w.Ports()}}
	cmd := &cobra.Command{}
	cmd.Flags().String("places", "", "")
	if err := cmd.Flags().Set("places", "at"); err != nil {
		t.Fatal(err)
	}
	if named, err := s.placesFile(cmd, "/made/at"); err != nil || len(named) != 1 {
		t.Errorf("a file of the bound: %d places, %v", len(named), err)
	}
	named, err := s.placesFile(cmd, "/made/over")
	if err == nil || named != nil || !strings.Contains(err.Error(), "could not be read") {
		t.Errorf("a file over the bound: %d places, %v", len(named), err)
	}
}

// TestAPlacesPathThatReadsAsALoginIsRefusedUnopened: such a path, for a new
// project or a pinned one, is refused before a folder is opened, and the
// refusal names the flag alone. Risk: the error of a file that is not there
// repeats a password.
func TestAPlacesPathThatReadsAsALoginIsRefusedUnopened(t *testing.T) {
	t.Parallel()
	for _, login := range typedLogins() {
		t.Run(login, func(t *testing.T) {
			t.Parallel()
			// a world with nothing seeded fails the test at any folder opened
			s := &session{p: Process{World: porttest.NewWorld(t).Ports()}}
			cmd := &cobra.Command{}
			cmd.Flags().String("places", "", "")
			if err := cmd.Flags().Set("places", login); err != nil {
				t.Fatal(err)
			}
			named, err := s.placesFile(cmd, login)
			if err == nil || named != nil || !strings.HasPrefix(err.Error(), "--places is given ") || strings.Contains(err.Error(), typedPassword) {
				t.Errorf("%d places, %v; want a refusal that names the flag and nothing of its value", len(named), err)
			}
		})
	}
}
