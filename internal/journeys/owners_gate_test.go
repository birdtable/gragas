package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestTheOwnersGateTranscripts: the two commands the owner's gate runs on a
// rulebook, check and preset --check, at 80 columns on a rulebook repository
// with its base named, each held whole, exit and both streams, by a golden.
// Planted: the same screen with one byte changed is not the golden's bytes, read from
// its file and never through uitest.Golden, so -update cannot write the plant.
// Risk: the gate's own screens change shape with no golden to show it.
func TestTheOwnersGateTranscripts(t *testing.T) {
	t.Parallel()
	dir, gate := gateRepo(t)
	env := map[string]string{"COLUMNS": "80"}
	maps.Copy(env, gate)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"owners-gate-check-80", []string{"check"}},
		{"owners-gate-preset-check-80", []string{"preset", "--check"}},
	} {
		r := run(t, dir, env, tc.args...)
		got := scrub(transcript(tc.args, r), dir)
		uitest.Golden(t, tc.name, got)

		want, err := os.ReadFile(filepath.Join("testdata", tc.name+".golden"))
		if err != nil {
			t.Fatal(err)
		}
		shown := strings.TrimRight(got, " \n") + "\n"
		if shown != string(want) {
			t.Errorf("%s: the screen is not the golden's bytes", tc.name)
		}
		planted := "%" + shown[1:]
		if planted == string(want) {
			t.Errorf("%s: a screen one byte off its golden is the golden", tc.name)
		}
	}
}
