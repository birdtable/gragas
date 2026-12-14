package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheGateRefusesAPathMatcherThatStartsWithAStarButNotTwoStarsAndASlash:
// the gate reads the pinned rulebook's scope.paths and fails on a *.go, which
// holds a root file alone; the rulebook as committed passes it. Planted: a
// rule whose scope.paths is *.go (red first: the check read no scope.paths),
// then **/*.go, which the gate lets by.
func TestTheGateRefusesAPathMatcherThatStartsWithAStarButNotTwoStarsAndASlash(t *testing.T) {
	t.Parallel()
	plant := func(glob string) func(dir string) {
		return func(dir string) {
			rules := "format: 3\npart: plant\nconcern: paths\nrules:\n  - id: plant.paths.1\n    statement: A planted rule.\n    strength: must\n    status: active\n    scope:\n      paths: [\"" + glob + "\"]\n"
			file := filepath.Join(dir, "rulebook", "base", "plant", "rules", "paths.yaml")
			if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(rules), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Run("the committed rulebook passes", func(t *testing.T) {
		t.Parallel()
		if code, out := exemptionsGate(t, day(fakeToday), nil); code != exitDone || strings.Contains(out, "scope.paths") {
			t.Errorf("exit %d, want %d and no path matcher finding\n%s", code, exitDone, out)
		}
	})
	t.Run("a planted *.go goes red", func(t *testing.T) {
		t.Parallel()
		code, out := exemptionsGate(t, day(fakeToday), plant("*.go"))
		if code != exitFailed || !strings.Contains(out, `plant.paths.1: scope.paths "*.go" starts with * but not **/`) {
			t.Errorf("exit %d, want %d and the finding for *.go\n%s", code, exitFailed, out)
		}
	})
	t.Run("**/*.go is held", func(t *testing.T) {
		t.Parallel()
		if _, out := exemptionsGate(t, day(fakeToday), plant("**/*.go")); strings.Contains(out, "scope.paths") {
			t.Errorf("**/*.go was refused\n%s", out)
		}
	})
}
