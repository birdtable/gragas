package journeys

import (
	"flag"
	"maps"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// recorder is a uitest.T that keeps whether the golden failed, so the plant
// below sees a changed golden refused without failing the test itself.
type recorder struct{ failed bool }

func (r *recorder) Helper()               {}
func (r *recorder) Errorf(string, ...any) { r.failed = true }
func (r *recorder) Fatalf(string, ...any) { r.failed = true }

// TestTheOwnersGateTranscripts: the two commands the owner's gate runs on a
// rulebook, check and preset --check, at 80 columns on a rulebook repository
// with its base named, each held whole, exit and both streams, by a golden.
// Planted: the same screen with one byte changed is refused, with no -update.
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

		t.Run(tc.name+" with one byte changed is refused", func(t *testing.T) {
			if u := flag.Lookup("update"); u != nil && u.Value.String() == "true" {
				t.Skip("-update writes the goldens; the plant would write its changed byte")
			}
			planted := "%" + got[1:]
			var rec recorder
			uitest.Golden(&rec, tc.name, planted)
			if !rec.failed {
				t.Errorf("%s: a screen one byte off its golden passed", tc.name)
			}
		})
	}
}
