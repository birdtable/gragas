package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
)

// TestReleaseTagWithoutAGitInTheSettingsIsNotReady: the settings name no
// git, so no tag can be made; the ending names programs.git and GRAGAS_GIT,
// and not PATH, and the run asks the repository nothing. Planted failure:
// tagWorld going on with no History.
func TestReleaseTagWithoutAGitInTheSettingsIsNotReady(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"rulebook.yaml": "format: 3\nname: example\nversion: 1.0.0\n"}, "release", "tag", "../out/1.0.0", "--apply")
	j.p.History = func(string) (port.History, error) { return nil, ErrNoGit }
	if code := j.run(); code != exit.NotReady {
		t.Fatalf("exit %d; want not ready\n%s", code, j.told())
	}
	if got := sayOf(j); !strings.Contains(got, "programs.git") || !strings.Contains(got, "GRAGAS_GIT") || strings.Contains(got, "PATH") {
		t.Errorf("the ending does not name programs.git and GRAGAS_GIT alone: %q", got)
	}
}
