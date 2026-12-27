package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnOptOutBesideAnOlderLockNamesTheReleaseNotes: the lock is read before
// anything is taken out, and setting the project up anew would leave the files
// for agents listed by no lock.
func TestAnOptOutBesideAnOlderLockNamesTheReleaseNotes(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", map[string]string{project.LockPath: `{"format":2}` + "\n"})
	lines := coreapi.Lines{Command: "gragas init --no-agents zed", Applies: "gragas init --no-agents zed --apply", Who: "gragas init"}
	got, _ := coreapi.AgentsOut(w.Ports(), root, []string{"zed"}, lines, "run-1", "v0.0.0-test").Preview(t.Context())
	if got.Cause == nil {
		t.Fatalf("ends %q, %+v; want a refusal", got.Word, got.Refusal)
	}
	said := got.Cause.Error()
	if !strings.Contains(said, "the release notes of gragas say how") || strings.Contains(said, "the release the pin names") {
		t.Errorf("refused as %q", said)
	}
}
