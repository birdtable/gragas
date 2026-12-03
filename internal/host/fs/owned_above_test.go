package fs_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/trust/trusttest"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheNamesListIsReadOnlyBelowFoldersThisAccountHolds (gragas#1800):
// both reads of the names list, the Tree's ReadOwned and the old engine's
// Files.Open, judge every folder on the way to it, so the four rows of the
// owned read's test are each refused, matching
// port.ErrNotOwned, with nothing read and a fix that names the folder: a
// list in a folder others can write; this account's other file put at the
// name by a hard link there; a missing list in such a folder; and a link
// on the way, in a folder of this account's, to a folder others can write
// that holds a list. The control, a list in a folder only this account
// writes, is read by both. Risk: an account that writes a folder above the
// list swaps it, and the names check reads the substitute with no notice.
// Planted: host/trust's walk of the folders above taken out, so each row
// reads the substitute, or answers a missing list as missing.
func TestTheNamesListIsReadOnlyBelowFoldersThisAccountHolds(t *testing.T) {
	t.Parallel()
	reads := map[string]func(path string) ([]byte, error){
		"the Tree's ReadOwned": newTree(t).ReadOwned,
		"Files.Open": func(path string) ([]byte, error) {
			f, err := (hostfs.Files{}).Open(path)
			if err != nil {
				return nil, err
			}
			defer func() { _ = f.Close() }()
			return io.ReadAll(f)
		},
	}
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
	// Each row makes its folders below base and answers the list's path and
	// the folder the refusal names, "" for the control.
	rows := []struct {
		name string
		make func(t *testing.T, base string) (list, named string)
	}{
		{"a list in a folder only this account writes is read", func(t *testing.T, base string) (string, string) {
			t.Helper()
			safe := folder(t, base, "safe", false)
			write(t, safe, map[string]string{"list": "mine\n"})
			return filepath.Join(safe, "list"), ""
		}},
		{"a list in a folder others can write is refused", func(t *testing.T, base string) (string, string) {
			t.Helper()
			open := folder(t, base, "open", true)
			write(t, open, map[string]string{"list": "theirs\n"})
			return filepath.Join(open, "list"), open
		}},
		{"this account's other file put at the name by a hard link is refused", func(t *testing.T, base string) (string, string) {
			t.Helper()
			safe, open := folder(t, base, "safe", false), folder(t, base, "open", true)
			write(t, safe, map[string]string{"other": "theirs\n"})
			if err := os.Link(filepath.Join(safe, "other"), filepath.Join(open, "list")); err != nil {
				t.Fatal(err)
			}
			return filepath.Join(open, "list"), open
		}},
		{"a missing list in a folder others can write is refused, not missing", func(t *testing.T, base string) (string, string) {
			t.Helper()
			open := folder(t, base, "open", true)
			return filepath.Join(open, "list"), open
		}},
		{"a link on the way to a folder others can write is refused", func(t *testing.T, base string) (string, string) {
			t.Helper()
			safe, open := folder(t, base, "safe", false), folder(t, base, "open", true)
			write(t, open, map[string]string{"list": "theirs\n"})
			link(t, open, filepath.Join(safe, "way"))
			return filepath.Join(safe, "way", "list"), open
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			list, named := row.make(t, t.TempDir())
			if real, err := confine.Resolve(named); named != "" && err == nil {
				named = real
			}
			for how, read := range reads {
				got, err := read(list)
				if named == "" {
					if err != nil || string(got) != "mine\n" {
						t.Errorf("%s: %q, %v; want the list read", how, got, err)
					}
					continue
				}
				if !errors.Is(err, port.ErrNotOwned) || got != nil {
					t.Errorf("%s: %q, %v; want nothing read and port.ErrNotOwned", how, got, err)
					continue
				}
				r, ok := errors.AsType[refusal](err)
				if !ok {
					t.Errorf("%s: the refusal %v says no why and fix through Refusal()", how, err)
					continue
				}
				if why, fix := r.Refusal(); !strings.Contains(why, named) || !strings.Contains(fix, named) {
					t.Errorf("%s: Refusal() = %q, %q; want both to name the folder %s", how, why, fix, named)
				}
			}
		})
	}
}
