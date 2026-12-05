package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/host/treepin"
)

// inClone is the clone's own releases folder at root: the pin-check tests read the release they
// placed there, so a pinned.ReleasesVar the run was given never sends them elsewhere.
func inClone(root string) (string, error) {
	return filepath.Join(root, filepath.FromSlash(pinned.Releases)), nil
}

// pinWorld is a repository whose releases folder holds one release, with a
// pin at hash (the release's own sum when hash is empty).
func pinWorld(t *testing.T, hash string) (root, dir string) {
	t.Helper()
	root = t.TempDir()
	dir = filepath.Join(root, filepath.FromSlash(pinned.Releases), "0123456789abcdef", "c0ffee")
	for name, text := range map[string]string{
		filepath.Join(dir, "rulebook", "rulebook.yaml"): "name: book\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if hash == "" {
		sum, err := treepin.Tree(dir, 100, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		hash = sum
	}
	pin := filepath.Join(root, filepath.FromSlash(pinned.PinFile))
	if err := os.MkdirAll(filepath.Dir(pin), 0o750); err != nil {
		t.Fatal(err)
	}
	text := "rulebook: book\nsource: https://example.com/book.git\nparts: [go]\nformat: 2\nversion: 1.0.0\ncontent_hash: " + hash + "\n"
	if err := os.WriteFile(pin, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, dir
}

// TestPinCheckHoldsTheReleaseToThePin: pin-check passes on the release at the
// pin's content hash, prints its folder alone with --print, and fails naming
// the line that places it when no copy is there or the copy is another
// release. Risk: a push tier that reads a book the pin does not name, or
// passes with none placed.
func TestPinCheckHoldsTheReleaseToThePin(t *testing.T) {
	t.Parallel()
	t.Run("ready", func(t *testing.T) {
		t.Parallel()
		root, dir := pinWorld(t, "")
		var o, e bytes.Buffer
		if code := pinCheck([]string{"-C", root}, &o, &e, inClone); code != exitDone || !strings.Contains(o.String(), "release 1.0.0 of book") {
			t.Errorf("pin-check = %d, %q %q; want a pass naming release 1.0.0 of book", code, o.String(), e.String())
		}
		o.Reset()
		if code := pinCheck([]string{"--print", "-C", root}, &o, &e, inClone); code != exitDone || o.String() != dir+"\n" {
			t.Errorf("pin-check --print = %d, %q; want %q", code, o.String(), dir+"\n")
		}
	})
	for _, c := range []struct{ name, hash string }{
		{"another release", "t2:" + strings.Repeat("0", 64)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, _ := pinWorld(t, c.hash)
			var o, e bytes.Buffer
			if code := pinCheck([]string{"-C", root}, &o, &e, inClone); code != exitFailed || !strings.Contains(e.String(), pinned.FetchLine) {
				t.Errorf("pin-check = %d, %q; want a failure naming %q", code, e.String(), pinned.FetchLine)
			}
		})
	}
	t.Run("none placed", func(t *testing.T) {
		t.Parallel()
		root, _ := pinWorld(t, "")
		if err := os.RemoveAll(filepath.Join(root, ".tools")); err != nil {
			t.Fatal(err)
		}
		var o, e bytes.Buffer
		if code := pinCheck([]string{"-C", root}, &o, &e, inClone); code != exitFailed || !strings.Contains(e.String(), pinned.FetchLine) {
			t.Errorf("pin-check = %d, %q; want a failure naming %q", code, e.String(), pinned.FetchLine)
		}
	})
	t.Run("a stray argument", func(t *testing.T) {
		t.Parallel()
		var o, e bytes.Buffer
		if code := runPinCheck(nil, []string{"x"}, &o, &e); code != exitUsage {
			t.Errorf("pin-check x = %d, want %d", code, exitUsage)
		}
	})
}
