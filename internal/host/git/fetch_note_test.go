package git_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/host/git"
)

// TestAFetchIsSaidBeforeItRuns: a release about to be fetched is said once,
// with the longest the fetch may take, and with what Say hides of the whole
// line hidden; the fetch of a silent host is then ended at that limit, so the
// line and the limit are one.
// Risk: a fetch that takes minutes on a slow line says nothing and reads as a
// run that hangs, the line prints a listed name, or it names another time than
// the one the fetch is ended at.
func TestAFetchIsSaidBeforeItRuns(t *testing.T) {
	t.Parallel()
	ssh := program(t, "ssh")
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	s, _, _ := serveHanging(t)
	writeFile(t, filepath.Join(w.home, ".ssh", "known_hosts"), s.known())
	var said []string
	g := git.WithWait(w.hostAdapter(t, func(cfg *git.Config) {
		cfg.SSH = ssh
		cfg.Say = func(word string) string {
			return strings.NewReplacer("127.0.0.1", "[hidden]", "1.0.0", "[version]").Replace(word)
		}
		cfg.Note = func(line string) { said = append(said, line) }
	}), 2*time.Second)
	// the error names the limit the fetch was ended at, gitrun's own
	_, err := g.Release(t.Context(), "ssh://127.0.0.1:"+s.port+sourcePath, "1.0.0")
	if err == nil || !strings.Contains(err.Error(), "(24s)") {
		t.Fatalf("Release of a host that sends nothing = %v, want the fetch ended at (24s)", err)
	}
	want := []string{"fetching release [version] of ssh://[hidden]:" + s.port + sourcePath + "; this may take up to 24s"}
	if !slices.Equal(said, want) {
		t.Errorf("said %q, want %q", said, want)
	}
}
