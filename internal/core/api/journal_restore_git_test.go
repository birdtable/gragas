package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestRestoreNeverReadsOrSaysAPathUnderGit: a closed run whose record names
// .git/config, a hook, .GIT/hooks/pre-commit or a path outside the root makes no line and reads no
// file: the restore is refused, naming the record's path, whatever the
// digests. Planted failure:
// restore without the check, which reads the file and prints rm for it.
func TestRestoreNeverReadsOrSaysAPathUnderGit(t *testing.T) {
	t.Parallel()
	for _, p := range []string{".git/config", ".git/hooks/post-checkout", ".GIT/hooks/pre-commit", "../outside.txt", "/outside.txt", "sub/../../x"} {
		j := newJournalWorld(t, map[string]string{"a.txt": "new"})
		j.ports.FileJournal = canned{j.ports.FileJournal, []model.FileRun{{
			ID: "r1", Outcome: "done", Began: now - 300,
			Kept: []model.FileKept{{Path: p, At: "/state/c/1"}},
		}}}
		got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
		if !errors.Is(err, coreapi.ErrUnsafePath) {
			t.Errorf("%s: restore ended %v, want %v", p, err, coreapi.ErrUnsafePath)
		}
		if len(got.Lines) != 0 || len(got.Files) != 0 {
			t.Errorf("%s: restore said %q and %v, want nothing", p, got.Lines, got.Files)
		}
	}
}

// TestRestoreNamesNoAddressInARecord: a record's path that is an address with
// a login is refused and not repeated, whether a line can carry it or not. No
// run writes a name with a colon, so none gets as far as its line. Planted
// failure: the path printed as the record holds it.
func TestRestoreNamesNoAddressInARecord(t *testing.T) {
	t.Parallel()
	const kept = "https:/someone:made-up@host.example/r"
	noLine := func([]string) (string, error) { return "", errors.New("no line holds it") }
	for name, c := range map[string]struct {
		path string
		line coreapi.Liner
		want error
	}{
		"a line carries it": {kept, posix, coreapi.ErrUnsafePath},
		"no line does":      {kept, noLine, coreapi.ErrNoLine},
		"outside the root":  {kept + "/../../../../x", posix, coreapi.ErrUnsafePath},
	} {
		j := newJournalWorld(t, map[string]string{"a.txt": "old"})
		j.ports.FileJournal = canned{j.ports.FileJournal, []model.FileRun{{
			ID: "r1", Outcome: "done", Began: now - 300, Kept: []model.FileKept{{Path: c.path, At: "/state/c/1"}},
		}}}
		_, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), c.line)
		if !errors.Is(err, c.want) || !strings.Contains(err.Error(), "(not shown)") || strings.Contains(err.Error(), "made-up") {
			t.Errorf("%s: %v, want %v without the address", name, err, c.want)
		}
	}
}
