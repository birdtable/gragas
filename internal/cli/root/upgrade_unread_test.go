package root

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
)

// namesUnreadable is an owned read that fails for the names list at list, for a
// reason of the disk's.
type namesUnreadable struct {
	port.Owned
	list string
}

func (o namesUnreadable) ReadOwned(path string) ([]byte, error) {
	if path == o.list {
		return nil, &fs.PathError{Op: "read", Path: path, Err: errors.New("input/output error")}
	}
	return o.Owned.ReadOwned(path)
}

// TestAnUpgradeUnderAListThatFailsToReadEndsNotReady: the command ends not ready
// on the list alone, offering no validate and the list's path unsaid.
//
// Risk: a job reads exit 2, as of a fault of gragas's own, or the screen says
// where the list lies. Planted: the error of the read given back as it is.
func TestAnUpgradeUnderAListThatFailsToReadEndsNotReady(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	// each stream is cut at its own length: all of them grow
	stdout, stderr, shown := len(j.sc.output()), len(j.sc.diag.Said), len(sayOf(j))
	names := filepath.Join(testenv.TempDir(t), "names")
	j.p.World.Owned = namesUnreadable{j.p.World.Owned, names}
	j.p.Config.NamesFile = names
	j.p.Args = []string{"upgrade"}
	code := j.run()
	all := fmt.Sprintf("closing %q\nstdout:\n%s\nstderr:\n%s\nshown:\n%s", j.sc.closing(),
		j.sc.output()[stdout:], strings.Join(j.sc.diag.Said[stderr:], "\n"), sayOf(j)[shown:])
	if code != exit.NotReady || !strings.Contains(all, "the names file could not be read") ||
		strings.Contains(all, names) || strings.Contains(all, "gragas validate") {
		t.Errorf("exit %d:\n%s", code, all)
	}
}
