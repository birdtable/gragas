package porttest_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheFakeBlobStopsWhereTheGitAdapterDoes: a blob of the cap is handed
// back, and one a byte past it matches ErrPastCap.
//
// boundary: maxBlob
func TestTheFakeBlobStopsWhereTheGitAdapterDoes(t *testing.T) {
	t.Parallel()
	const cap4MiB = 4 << 20
	at, past := strings.Repeat("a", cap4MiB), strings.Repeat("a", cap4MiB+1)
	w := porttest.NewWorld(t)
	root := w.Seed("repo", nil)
	w.SeedRepo(root, porttest.Repo{Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{"at": at, "past": past}}}})
	h := w.Ports().History
	if b, err := h.Blob(context.Background(), root, "c0", "at"); err != nil || len(b) != cap4MiB {
		t.Errorf("at the cap: %d bytes and %v", len(b), err)
	}
	if b, err := h.Blob(context.Background(), root, "c0", "past"); !errors.Is(err, port.ErrPastCap) || b != nil {
		t.Errorf("past the cap: %d bytes and %v, want ErrPastCap", len(b), err)
	}
}
