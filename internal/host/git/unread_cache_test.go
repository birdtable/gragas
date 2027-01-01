package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/port"
)

// TestAFetchedReleaseThatCannotBeReadIsNotCalledUnfetched: a release that was
// fetched, and whose tag the cache's repository can no longer read, is
// port.ErrCacheUnread, names the tag, and does not match port.ErrNotFetched: a
// check goes on without a release never fetched, and must not go on without one
// it failed to read. A tag the cache never held stays port.ErrNotFetched.
// Planted failure: git's silent exit 1 taken for "no such tag".
func TestAFetchedReleaseThatCannotBeReadIsNotCalledUnfetched(t *testing.T) {
	t.Parallel()
	if !testenv.KeepsModes(t) {
		return
	}
	shut := func(t *testing.T, path string) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(path, info.Mode().Perm()); err != nil {
				t.Error(err)
			}
		})
	}
	for name, spoil := range map[string]func(t *testing.T, repo, commit string){
		"the tag's ref": func(t *testing.T, repo, _ string) {
			t.Helper()
			shut(t, filepath.Join(repo, "refs", "tags", "v1"))
		},
		"the folder of the refs": func(t *testing.T, repo, _ string) {
			t.Helper()
			shut(t, filepath.Join(repo, "refs", "tags"))
		},
		"the commit gone from a loose ref": func(t *testing.T, repo, commit string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(repo, "refs", "tags", "v1"), []byte(strings.Repeat("1", len(commit))+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"the commit gone from a packed ref": func(t *testing.T, repo, commit string) {
			t.Helper()
			line := strings.Repeat("1", len(commit)) + " refs/tags/v1\n"
			if err := os.WriteFile(filepath.Join(repo, "packed-refs"), []byte(line), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(repo, "refs", "tags", "v1")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRemote(t, map[string]string{"a": "a"})
			g := w.adapter(t)
			root, err := g.Fetch(t.Context(), w.src, "v1")
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if _, err := g.Fetched(t.Context(), w.src, "v9"); !errors.Is(err, port.ErrNotFetched) {
				t.Fatalf("Fetched of a tag never fetched = %v; want port.ErrNotFetched", err)
			}
			spoil(t, filepath.Dir(string(root))+".git", filepath.Base(string(root)))
			for read, err := range map[string]error{
				"Fetched": second(g.Fetched(t.Context(), w.src, "v1")),
				"TagInfo": second(g.TagInfo(t.Context(), w.src, "v1")),
			} {
				if !errors.Is(err, port.ErrCacheUnread) || errors.Is(err, port.ErrNotFetched) || !strings.Contains(err.Error(), "the tag v1 of") {
					t.Errorf("%s = %v; want port.ErrCacheUnread naming the tag, and not port.ErrNotFetched", read, err)
				}
			}
		})
	}
}

func second[T any](_ T, err error) error { return err }
