package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/host/treepin"
)

// pinWorld is a repository whose releases folder holds one release, with a
// pin and a fingerprint file at hash (the release's own sum when hash is empty).
func pinWorld(t *testing.T, hash string) (root, dir string) {
	t.Helper()
	root = testenv.TempDir(t)
	dir = filepath.Join(root, filepath.FromSlash(pinned.Releases), "0123456789abcdef", "c0ffee")
	for name, text := range map[string]string{
		filepath.Join(dir, "rulebook", "rulebook.yaml"): "name: book\nversion: 1.0.0\n",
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
	text := onePin(`"name":"book","source":"https://example.com/book.git","version":"1.0.0"`, `"part:go"`)
	if err := os.WriteFile(pin, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(pinned.FingerprintFile)), []byte(hash+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, dir
}

// TestPinCheckHoldsTheReleaseToThePin: pin-check passes on the release at the
// fingerprint file's hash, prints its folder alone with --print, fails naming
// the line that places it when no copy is there or the copy is another
// release, and fails naming the file when it does not hold one digest. Each run is given no environment, so it reads the clone's own
// releases folder, where pinWorld placed the release, whatever pinned.ReleasesVar
// the run has. Risk: a push tier that reads a book the pin does not name, or
// passes with none placed.
func TestPinCheckHoldsTheReleaseToThePin(t *testing.T) {
	t.Parallel()
	t.Run("ready", func(t *testing.T) {
		t.Parallel()
		root, dir := pinWorld(t, "")
		var o, e bytes.Buffer
		if code := runPinCheck(nil, []string{"-C", root}, &o, &e); code != exitDone || !strings.Contains(o.String(), "release 1.0.0 of book") {
			t.Errorf("pin-check = %d, %q %q; want a pass naming release 1.0.0 of book", code, o.String(), e.String())
		}
		o.Reset()
		if code := runPinCheck(nil, []string{"--print", "-C", root}, &o, &e); code != exitDone || o.String() != dir+"\n" {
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
			if code := runPinCheck(nil, []string{"-C", root}, &o, &e); code != exitFailed || !strings.Contains(e.String(), pinned.FetchLine) {
				t.Errorf("pin-check = %d, %q; want a failure naming %q", code, e.String(), pinned.FetchLine)
			}
		})
	}
	for name, text := range map[string]string{"an empty file": "", "no digest": "one\n"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, _ := pinWorld(t, "")
			if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(pinned.FingerprintFile)), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			var o, e bytes.Buffer
			if code := runPinCheck(nil, []string{"-C", root}, &o, &e); code != exitFailed || !strings.Contains(e.String(), pinned.FingerprintFile) {
				t.Errorf("pin-check = %d, %q; want a failure naming %s", code, e.String(), pinned.FingerprintFile)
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
		if code := runPinCheck(nil, []string{"-C", root}, &o, &e); code != exitFailed || !strings.Contains(e.String(), pinned.FetchLine) {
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
