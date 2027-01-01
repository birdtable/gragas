package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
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

// TestARefWrittenWhileItIsAskedForIsNotAReadThatFailed: another run's fetch
// writes the tag's ref after git answered that there is none. That read is
// port.ErrNotFetched, and does not say the cache could not be read.
// Planted failure: the ref looked for only after git answered.
func TestARefWrittenWhileItIsAskedForIsNotAReadThatFailed(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"a": "a"})
	root, err := w.adapter(t).Fetch(t.Context(), w.src, "v1")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	ref := filepath.Join(filepath.Dir(string(root))+".git", "refs", "tags", "v9")
	for _, read := range []string{"Fetched", "TagInfo"} {
		g := w.adapterUsing(t, git.StandIn(t, filestest.Private(t),
			git.Rule{Has: []string{" rev-parse ", "refs/tags/v9"}, Answer: git.Answer{Mark: ref, Code: 1}},
			git.Always(git.Answer{Run: configtest.Git(t)})))
		if read == "Fetched" {
			_, err = g.Fetched(t.Context(), w.src, "v9")
		} else {
			_, err = g.TagInfo(t.Context(), w.src, "v9")
		}
		if !errors.Is(err, port.ErrNotFetched) || errors.Is(err, port.ErrCacheUnread) {
			t.Errorf("%s = %v; want port.ErrNotFetched", read, err)
		}
		if err := os.Remove(ref); err != nil {
			t.Fatalf("the stand-in wrote no ref: %v", err)
		}
	}
}

// TestTheCacheKeepsItsRefsInFiles: the cache's repository is made with the
// files ref format, whatever the git was built to default to, since a tag it
// cannot read is looked for in files; a git with no --ref-format, as before
// 2.45, which ends 129 on it, still makes the cache.
// Planted failures: the format left to git; the option's refusal not retried.
func TestTheCacheKeepsItsRefsInFiles(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	if _, err := g.Fetch(t.Context(), w.src, "v1"); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	asked := false
	for _, r := range g.Ran() {
		asked = asked || r.Verb == "init-cache" && slices.Contains(r.Argv, "--ref-format=files")
	}
	if !asked {
		t.Error("no init of the cache asked for the files ref format")
	}
	old := newRemote(t, map[string]string{"a": "a"})
	og := old.adapterUsing(t, git.StandIn(t, filestest.Private(t),
		git.Rule{Has: []string{" init ", "--ref-format=files"}, Answer: git.Answer{Err: "error: unknown option `ref-format=files'\n", Code: 129}},
		git.Always(git.Answer{Run: configtest.Git(t)})))
	if _, err := og.Fetch(t.Context(), old.src, "v1"); err != nil {
		t.Errorf("Fetch with a git that has no --ref-format = %v; want the cache made", err)
	}
}

func second[T any](_ T, err error) error { return err }
