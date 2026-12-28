package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAStepThatWritesThePathIsNamedWithTheWayOut: the CI line stands in a
// workflow and an earlier step spoils it, so the finding names that step, its
// line and the way out, and its fix offers no new file.
// Risk: a user adds a second workflow and keeps the first. Planted failure: the
// reason with no step in it, and the fix of a missing line.
func TestAStepThatWritesThePathIsNamedWithTheWayOut(t *testing.T) {
	t.Parallel()
	const write = `echo "$t" >> "$GITHUB_PATH"`
	files := wired()
	files[wiredCI] = ciFile("      - name: Install the linter\n        run: " + write + "\n      - run: " + wiredCILine + "\n")
	for _, f := range ofKind(wiringOf(t, files), model.GateWiringMissing) {
		if f.Entity != "the CI line" {
			continue
		}
		for _, want := range []string{wiredCI, `step "Install the linter"`, "`" + write + "`", "into $RUNNER_TEMP/gragas-bin", `echo "$RUNNER_TEMP/gragas-bin" >> "$GITHUB_PATH"`} {
			if !strings.Contains(f.Msg, want) {
				t.Errorf("the finding does not say %q: %s", want, f.Msg)
			}
		}
		if !strings.Contains(f.Fix, `step "Install the linter"`) || !strings.Contains(f.Fix, wiredCI) || strings.Contains(f.Fix, "gragas.yml") {
			t.Errorf("the fix = %q", f.Fix)
		}
		return
	}
	t.Error("no finding of the CI line")
}
