package pinned_test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/host/treepin"
)

// pinText is a pin of release 1.0.0 at hash.
func pinText(hash string) string {
	return "rulebook: book\nsource: https://example.com/book.git\nparts: [go]\nformat: 2\nversion: 1.0.0\n" + hash
}

// world is a repository at a folder of the test's own whose releases folder holds one
// release, and the content hash that release sums to.
func world(t *testing.T) (root, dir, sum string) {
	t.Helper()
	root = t.TempDir()
	dir = filepath.Join(root, filepath.FromSlash(pinned.Releases), "0123456789abcdef", "c0ffee")
	write(t, filepath.Join(dir, "rulebook", "rulebook.yaml"), "name: book\n")
	write(t, filepath.Join(dir, "presets", "a", "a.yml"), "a: 1\n")
	// the source's bare repository beside the releases is no release
	write(t, filepath.Join(root, filepath.FromSlash(pinned.Releases), "0123456789abcdef.git", "HEAD"), "ref: x\n")
	sum, err := treepin.Tree(dir, 100, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return root, dir, sum
}

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestBookIsTheReleaseAtThePinsHash: the folder whose tree sums to the pin's content_hash is
// the book; a pin with no release there, at another hash, or with no hash at all is an error,
// and each that a placing fixes names the line that places it. Risk: a test reading a release
// the pin does not name, or skipping when none is placed.
func TestBookIsTheReleaseAtThePinsHash(t *testing.T) {
	t.Parallel()
	root, dir, sum := world(t)
	write(t, filepath.Join(root, filepath.FromSlash(pinned.PinFile)), pinText("content_hash: "+sum+"\n"))
	rel, err := pinned.Book(root)
	if err != nil || rel.Dir != dir || rel.Pin.ContentHash != sum {
		t.Fatalf("Book = %+v, %v; want %s at %s", rel, err, dir, sum)
	}
	for _, c := range []struct{ name, pin, want string }{
		{"another hash", pinText("content_hash: t2:" + strings.Repeat("0", 64) + "\n"), pinned.FetchLine},
		{"no hash", pinText(""), "no content_hash"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, _, _ := world(t)
			write(t, filepath.Join(root, filepath.FromSlash(pinned.PinFile)), c.pin)
			if _, err := pinned.Book(root); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Book = %v; want an error naming %q", err, c.want)
			}
		})
	}
	t.Run("none placed", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		write(t, filepath.Join(root, filepath.FromSlash(pinned.PinFile)), pinText("content_hash: "+sum+"\n"))
		if _, err := pinned.Book(root); err == nil || !strings.Contains(err.Error(), pinned.FetchLine) {
			t.Errorf("Book with no releases folder = %v; want an error naming %q", err, pinned.FetchLine)
		}
	})
}

// TestABookLookupChangesNothing: Book reads the releases folder and writes nothing in it, so
// the tests that read the book in parallel never race a write. Risk: a lookup that places,
// marks or tidies a release.
func TestABookLookupChangesNothing(t *testing.T) {
	t.Parallel()
	root, _, sum := world(t)
	write(t, filepath.Join(root, filepath.FromSlash(pinned.PinFile)), pinText("content_hash: "+sum+"\n"))
	before := snapshot(t, root)
	if _, err := pinned.Book(root); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, root); !maps.Equal(before, after) {
		t.Errorf("the lookup changed the repository: %v, then %v", before, after)
	}
}

// snapshot is every path below root with its mode, size and time of change.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", p, err)
		}
		out[p] = fmt.Sprint(info.Mode(), info.ModTime(), info.Size())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}
