package tool_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/port"
)

// TestALinkedFolderThatLeadsElsewhereIsNotGranted: a linked folder, whether
// the one the program resolves from or one above a config, whose real path is
// no longer the one it had at Bind ends the step, naming the folder, and
// nothing is started.
// Planted: the grant not compared with Bind's (red).
func TestALinkedFolderThatLeadsElsewhereIsNotGranted(t *testing.T) {
	t.Parallel()
	for name, above := range map[string]bool{"the folder resolved from": false, "a folder above": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			deps, other := private(t), private(t)
			_, tl, s, mark := heldStep(t, private(t), deps)
			if above {
				s.Scratch.Linked, s.Scratch.LinkedAbove = "", []string{filepath.ToSlash(deps)}
			}
			r := bind(t, tl, s)
			if err := os.Rename(deps, deps+"-was"); err != nil {
				t.Fatal(err)
			}
			testenv.Link(t, other, deps)
			_, err := stepRunOf(t, r)
			if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), filepath.ToSlash(deps)) {
				t.Errorf("the step = %v, want port.ErrRefused naming %s", err, deps)
			}
			if _, err := os.Lstat(mark); err == nil {
				t.Error("the program ran")
			}
		})
	}
}
