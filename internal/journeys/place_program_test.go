package journeys

import (
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// On Windows the build's folder holds a copy, not a second name of the testkit's own file.
func TestAPlacedProgramIsAFileOfItsOwnWhereNoLinkIsAsked(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	src, dst := filepath.Join(dir, "built"), filepath.Join(dir, "placed")
	if err := os.WriteFile(src, []byte("program"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := placeProgram(src, dst, false); err != nil {
		t.Fatal(err)
	}
	of, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	at, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(of, at) {
		t.Error("the placed program is a second name of the built one; want a file of its own")
	}
}
