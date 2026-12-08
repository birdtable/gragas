package journeys

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPresetInAProjectWhoseReleaseMakesNoLintPresetEndsNotReady: a release
// that makes no golangci-lint preset (no plugin writes one) ends 4 and writes
// nothing.
// Risk: a project file written from nothing.
func TestPresetInAProjectWhoseReleaseMakesNoLintPresetEndsNotReady(t *testing.T) {
	t.Parallel()
	env, _ := folders(t)
	dir := projectRepo(t, "gate")
	if r := run(t, dir, env, "preset", "--apply"); r.code != 4 {
		t.Errorf("exit %d, want 4\n%s%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".golangci.yml")); err == nil {
		t.Error("a file was written")
	}
}
