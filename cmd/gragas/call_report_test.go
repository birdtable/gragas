package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheSlowestCallIsWrittenWholeThroughTheWriter: each call that is the
// slowest yet is written, whole, through host/fs's Writer to the file the
// stamp names, and a call no slower writes nothing; a write that fails is
// kept, ends the writes and changes nothing else. Risk: the report names a call that was not
// the slowest, or a torn file, and run-gragas warns of the wrong plugin or of
// none. The 1 s and second 7 s calls are the in-test controls: no write.
func TestTheSlowestCallIsWrittenWholeThroughTheWriter(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	report := filepath.Join(dir, "report.json")
	// The tree lets go of dir before it is removed: Windows refuses to remove a folder held open.
	tree := &hostfs.Tree{}
	t.Cleanup(func() {
		if err := tree.Close(); err != nil {
			t.Errorf("let go of the folders: %v", err)
		}
	})
	calls := callsOf(tree, "", report)
	if calls.limit != 0 || calls.done == nil {
		t.Fatalf("a report stamp gave a limit of %s and done %v; want the product's and a done", calls.limit, calls.done != nil)
	}
	for _, c := range []struct {
		name string
		took time.Duration
		want string
	}{
		{"first", 2 * time.Second, "first\tplan\t2000000000\n"},
		{"quicker", time.Second, "first\tplan\t2000000000\n"},
		{"slowpoke", 7 * time.Second, "slowpoke\tplan\t7000000000\n"},
		{"as slow", 7 * time.Second, "slowpoke\tplan\t7000000000\n"},
	} {
		calls.done(c.name, plugin.OpPlan, c.took)
		if b, err := os.ReadFile(report); err != nil || string(b) != c.want {
			t.Errorf("after %s's call, the report holds %q, %v; want %q", c.name, b, err, c.want)
		}
	}
	if none := callsOf(&hostfs.Tree{}, "", ""); none.done != nil {
		t.Error("no report stamp gave a done; want none, so the host times no call")
	}
	writes := 0
	full := errors.New("the disk is full")
	failing := slowestCall{write: func([]byte) error { writes++; return full }}
	failing.done("slowpoke", plugin.OpPlan, time.Second)
	failing.done("slower", plugin.OpPlan, 2*time.Second)
	if writes != 1 || !errors.Is(failing.lost, full) {
		t.Errorf("after a write that failed, %d writes were tried and %v kept; want one, and the failure kept", writes, failing.lost)
	}
}
