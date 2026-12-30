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
	for claim, c := range map[string]struct {
		start string
		want  bool
	}{
		"a line that is not filled may be named": {start: "", want: true},
		"a file no text names is not":            {start: "dir/start.x", want: false},
		"a file a text names is":                 {start: "dir/b", want: true},
	} {
		if got := mayName(repo, tracked, "lock.json", []string{"dir/other.x", c.start}); got != c.want {
			t.Errorf("%s: mayName of the start %q = %t, want %t", claim, c.start, got, c.want)
		}
	}
}
