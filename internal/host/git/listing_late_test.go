package git_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port"
)

// TestAListingAtItsDeadlineSaysTheHostWasNotInTime: a host that takes the
// connection and never lists ends the listing with port.ErrListingLate, a
// failure that says so over the deadline's own cause. Risk: a late host is
// told as a failed git, and the run speaks of the ssh agent.
func TestAListingAtItsDeadlineSaysTheHostWasNotInTime(t *testing.T) {
	t.Parallel()
	ssh := program(t, "ssh")
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	s, _, _ := serveHanging(t)
	writeFile(t, filepath.Join(w.home, ".ssh", "known_hosts"), s.known())
	g := git.WithWait(w.hostAdapter(t, func(cfg *git.Config) { cfg.SSH = ssh }), 5*time.Second)
	got, _, err := g.Versions(t.Context(), "ssh://127.0.0.1:"+s.port+sourcePath)
	var failed *git.Failed
	if !errors.Is(err, port.ErrListingLate) || !errors.Is(err, git.ErrDeadline) || !errors.As(err, &failed) {
		t.Fatalf("Versions = %q, %v; want a failure that the host was not in time", got, err)
	}
	if !strings.Contains(err.Error(), port.ErrListingLate.Error()) {
		t.Errorf("says %q, want %q", err, port.ErrListingLate)
	}
}
