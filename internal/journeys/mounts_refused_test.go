package journeys

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust"
	testenv "github.com/birdtable/go-testkit"
)

// TestARefusedMountEntryIsNeverSaid: a folder of GRAGAS_MOUNTS that go-files
// refuses as an entry, and one mountsOf refuses, end the run naming the entry
// by its place, with no part of it on stdout, on stderr or in --json. The
// home lies under the folder too. go-files does not judge an entry on every
// system: where it judges none, the run does not refuse the folder. Planted:
// the refusal's own words said.
func TestARefusedMountEntryIsNeverSaid(t *testing.T) {
	t.Parallel()
	top := testenv.TempDir(t)
	mine := filepath.Join(top, "secretfolder")
	if err := os.MkdirAll(mine, 0o700); err != nil {
		t.Fatal(err)
	}
	// go-files refuses an entry that is not absolute wherever it judges one
	_, probe := trust.Path(mine, trust.Folder, trust.Who{Mounts: []string{"relative"}})
	judged := errors.Is(probe, trust.ErrMountEntry)
	if !judged {
		t.Log("go-files judges no mount entry on this system: the folder is held to pass unjudged")
	}
	for _, c := range []struct {
		name, entry string
		refused     bool
	}{
		{"refused by go-files", mine, judged},
		{"refused by its form", filepath.Join("secretfolder", "x"), true},
	} {
		env := map[string]string{"GRAGAS_MOUNTS": c.entry}
		for _, args := range [][]string{{"status"}, {"status", "--json"}} {
			r := run(t, mine, env, args...)
			said := r.stdout + r.stderr
			if c.refused && strings.Contains(said, "secretfolder") {
				t.Errorf("%s, %q says part of the entry:\n%s", c.name, args, said)
			}
			if strings.Contains(flat(said), "GRAGAS_MOUNTS's 1st entry") != c.refused {
				t.Errorf("%s, %q: exit %d, want the 1st entry refused by its place: %v\n%s", c.name, args, r.code, c.refused, said)
			}
		}
	}
}
