package coreapi

import (
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestALineThatIsNotFilledMayBeNamedAnywhere: a run line gragas could not fill
// starts a file it cannot name, so no look at the project's files frees its
// tool, and one it could fill is free where none names the file.
// Planted failure: mayName that looks for the empty start's last name, ".".
func TestALineThatIsNotFilledMayBeNamedAnywhere(t *testing.T) {
	t.Parallel()
	repo, tracked := fstest.MapFS{"a": {Data: []byte("b\n")}}, audit.TrackedFiles{Known: true, Paths: []string{"a"}}
	for start, want := range map[string]bool{"": true, "dir/start.x": false, "dir/b": true} {
		if got := mayName(repo, tracked, "lock.json", []string{"dir/other.x", start}); got != want {
			t.Errorf("mayName of the start %q = %t, want %t", start, got, want)
		}
	}
}
