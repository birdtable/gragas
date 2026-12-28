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
	// as TestAFetchAtItsDeadlineEndsItsSSH: a listing is given twelve times
	// the wait too, and a try whose ssh was not reached in time says nothing,
	// so the wait is doubled
	for wait := time.Second; ; wait *= 2 {
		w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
		s, reached, _ := serveHanging(t)
		writeFile(t, filepath.Join(w.home, ".ssh", "known_hosts"), s.known())
		g := git.WithWait(w.hostAdapter(t, func(cfg *git.Config) { cfg.SSH = ssh }), wait)
		got, _, err := g.Versions(t.Context(), "ssh://127.0.0.1:"+s.port+sourcePath)
		var failed *git.Failed
		if !errors.Is(err, port.ErrListingLate) || !errors.Is(err, git.ErrDeadline) || !errors.As(err, &failed) {
			t.Fatalf("Versions = %q, %v; want a failure that the host was not in time", got, err)
		}
		if !strings.Contains(err.Error(), port.ErrListingLate.Error()) {
			t.Errorf("says %q, want %q", err, port.ErrListingLate)
		}
		select {
		case <-reached:
			return
		default:
			if wait >= 8*time.Second {
				t.Fatalf("the ssh never reached the server, even given a wait of %s", wait)
			}
		}
	}
}
