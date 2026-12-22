package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestARefusedMountEntryIsNeverSaid: a folder of GRAGAS_MOUNTS that go-files
// refuses as an entry, and one mountsOf refuses, end the run naming the entry
// by its place, with no part of it on stdout, on stderr or in --json. The
// home lies under the folder too. Planted: the refusal's own words said.
func TestARefusedMountEntryIsNeverSaid(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	mine := filepath.Join(top, "secretfolder")
	if err := os.MkdirAll(mine, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, entry := range map[string]string{"refused by go-files": mine, "refused by its form": filepath.Join("secretfolder", "x")} {
		env := map[string]string{"GRAGAS_MOUNTS": entry}
		for _, args := range [][]string{{"status"}, {"status", "--json"}} {
			r := run(t, mine, env, args...)
			said := r.stdout + r.stderr
			if strings.Contains(said, "secretfolder") {
				t.Errorf("%s, %q says part of the entry:\n%s", name, args, said)
			}
			if !strings.Contains(flat(said), "GRAGAS_MOUNTS's 1st entry") {
				t.Errorf("%s, %q: exit %d, want the 1st entry refused by its place:\n%s", name, args, r.code, said)
			}
		}
	}
}
