package coreapi

import (
	"context"
	"strings"
	"testing"

	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestASubmoduleIsNoTrackedFile: the index's listing marks its submodules, and
// whoever asks for the tracked files gets none of them.
// Planted: the listing answered as it came (red).
func TestASubmoduleIsNoTrackedFile(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedRepo("/repo", porttest.Repo{
		Index:           map[string]string{"a.txt": "a"},
		IndexSubmodules: map[string]string{"sub": strings.Repeat("1", 40)},
	})
	got, err := indexFiles(context.Background(), w.Ports().History, "/repo")
	if err != nil || len(got) != 1 || got[0].Path != "a.txt" {
		t.Errorf("indexFiles = %+v, %v, want a.txt alone", got, err)
	}
}
