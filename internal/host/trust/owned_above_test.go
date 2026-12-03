package trust

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gotrust "github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"

	testenv "github.com/birdtable/go-testkit"
)

// TestTheOwnedReadJudgesTheFoldersAbove (gragas#1800): ReadOwned judges
// every name on the way to the file, not the file alone, so an account that
// may write a folder on the way cannot have another file read at the name.
// Each of the four rows is refused,
// with nothing read, a refusal that matches go-files' ErrNotOwners and a fix
// that names the folder, of the reason FolderAbove (gragas#1897): a file in
// a folder others can write; this
// account's other file put at the name by a hard link there; a missing file
// in such a folder; and a link on the way, in a folder of this account's,
// to a folder others can write that holds a file. The control, a file in a
// folder only this account writes, is read. Risk: the names list, the
// settings file or the tools file is swapped by an account that writes a
// folder above it and read with no notice (A48, cli.config.12). Planted:
// the walk of the folders above taken out, so each row reads the
// substitute, or answers fs.ErrNotExist for the missing one; above's
// refusal with no reason (every row red, as Other).
func TestTheOwnedReadJudgesTheFoldersAbove(t *testing.T) {
	t.Parallel()
	// folder makes a folder only this account may write, below a base of
	// the test's own, and lets others write it when open.
	folder := func(t *testing.T, base, name string, open bool) string {
		t.Helper()
		p := filepath.Join(base, name)
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if open {
			trusttest.Loosen(t, p, trusttest.OthersWrite)
		}
		return p
	}
	put := func(t *testing.T, p, text string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// refused wants the folder named as the walk names it: with the links
	// on the way to it resolved, as a system's temporary folder may hold one.
	refused := func(t *testing.T, data []byte, err error, dir string) {
		t.Helper()
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		o, ok := errors.AsType[*Owned](err)
		switch {
		case !ok || data != nil:
			t.Fatalf("%q, %v; want nothing read, refused as *Owned", data, err)
		case !errors.Is(err, gotrust.ErrNotOwners) || errors.Is(err, fs.ErrNotExist):
			t.Errorf("%v; want it to match ErrNotOwners and not fs.ErrNotExist", err)
		case !strings.Contains(o.Why, "another account can change") || !strings.Contains(o.Why, dir):
			t.Errorf("why %q; want the folder %s named as one another account can change", o.Why, dir)
		case !strings.Contains(o.Fix, dir):
			t.Errorf("fix %q; want a line that names the folder %s", o.Fix, dir)
		case o.Reason != FolderAbove:
			t.Errorf("reason %d; want FolderAbove (%d), so a reader that must not print the words says its own fix", o.Reason, FolderAbove)
		}
	}
	t.Run("a file in a folder only this account writes is read", func(t *testing.T) {
		t.Parallel()
		safe := folder(t, t.TempDir(), "safe", false)
		put(t, filepath.Join(safe, "list"), "mine\n")
		if data, err := ReadOwned(filepath.Join(safe, "list"), nil); err != nil || string(data) != "mine\n" {
			t.Errorf("%q, %v; want it read", data, err)
		}
	})
	t.Run("a file in a folder others can write is refused", func(t *testing.T) {
		t.Parallel()
		open := folder(t, t.TempDir(), "open", true)
		put(t, filepath.Join(open, "list"), "theirs\n")
		data, err := ReadOwned(filepath.Join(open, "list"), nil)
		refused(t, data, err, open)
	})
	t.Run("this account's other file put at the name by a hard link is refused", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		safe, open := folder(t, base, "safe", false), folder(t, base, "open", true)
		put(t, filepath.Join(safe, "other"), "theirs\n")
		if err := os.Link(filepath.Join(safe, "other"), filepath.Join(open, "list")); err != nil {
			t.Fatal(err)
		}
		data, err := ReadOwned(filepath.Join(open, "list"), nil)
		refused(t, data, err, open)
	})
	t.Run("a missing file in a folder others can write is refused, not missing", func(t *testing.T) {
		t.Parallel()
		open := folder(t, t.TempDir(), "open", true)
		data, err := ReadOwned(filepath.Join(open, "list"), nil)
		refused(t, data, err, open)
	})
	t.Run("a link on the way to a folder others can write is refused", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		safe, open := folder(t, base, "safe", false), folder(t, base, "open", true)
		put(t, filepath.Join(open, "list"), "theirs\n")
		testenv.Link(t, open, filepath.Join(safe, "way"))
		data, err := ReadOwned(filepath.Join(safe, "way", "list"), nil)
		refused(t, data, err, open)
	})
}
