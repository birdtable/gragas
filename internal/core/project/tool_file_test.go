package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAToolsFileOfEightMiBIsReadAndOneByteMoreRefused holds the most read of a
// tool's own file, through the tree's bounded read as each reader of one asks
// for it. Planted failure: a larger bound, the longer file read.
// boundary: MaxToolFile
func TestAToolsFileOfEightMiBIsReadAndOneByteMoreRefused(t *testing.T) {
	t.Parallel()
	for size, read := range map[int]bool{8 << 20: true, 8<<20 + 1: false} {
		w := porttest.NewWorld(t)
		root := w.Seed("proj", map[string]string{"tool.json": string(make([]byte, size))})
		data, err := w.Ports().Tree.ReadWithin(root, "tool.json", project.MaxToolFile, port.SoleName)
		if read && (err != nil || len(data) != size) {
			t.Errorf("%d bytes: %d read, error %v; want them all", size, len(data), err)
		}
		if !read && (err == nil || !strings.Contains(err.Error(), "over the 8388608 bytes allowed") || len(data) != 0) {
			t.Errorf("%d bytes: %d read, error %v; want none, over the bound", size, len(data), err)
		}
	}
}
