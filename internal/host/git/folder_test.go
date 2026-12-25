package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// versions makes a versions folder holding the release 1.2.3 with files.
func versions(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
	if err := os.MkdirAll(filepath.Join(dir, "1.2.3"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "1.2.3"), files)
	return dir
}

func TestFolderSourceIsFetchedAndAnsweredFromTheCache(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	dir := versions(t, map[string]string{"bundle.json": "{}", "p/x.txt": "x"})
	ctx := t.Context()

	if _, err := g.Fetched(ctx, dir, "v1.2.3"); !errors.Is(err, port.ErrNotFetched) {
		t.Fatalf("Fetched before a Fetch = %v; want port.ErrNotFetched", err)
	}
	root, err := g.Fetch(ctx, dir, "v1.2.3")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(string(root), "p", "x.txt"))
	if err != nil || string(got) != "x" {
		t.Fatalf("the copy holds %q, %v; want x", got, err)
	}
	again, err := g.Fetched(ctx, dir, "v1.2.3")
	if err != nil || again != root {
		t.Fatalf("Fetched = %q, %v; want %q", again, err, root)
	}
	info, err := g.TagInfo(ctx, dir, "v1.2.3")
	if err != nil || !info.Folder || info.Commit != "" || info.Message != "" {
		t.Fatalf("TagInfo = %+v, %v; want a folder with no commit and no message", info, err)
	}
	sum, err := g.Sum(ctx, root)
	if err != nil || !strings.HasPrefix(sum, "t2:") {
		t.Fatalf("Sum = %q, %v; want a t2 fingerprint", sum, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "1.2.3", "p", "x.txt"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err = g.Fetch(ctx, dir, "v1.2.3")
	if err != nil {
		t.Fatalf("second Fetch: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(string(root), "p", "x.txt")); string(got) != "y" {
		t.Errorf("a refetch holds %q; want the changed byte y", got)
	}
	if again, err := g.Sum(ctx, root); err != nil || again == sum {
		t.Errorf("Sum after the change = %q, %v; want another fingerprint than %q", again, err, sum)
	}
}

func TestFolderSourceRefusesWhatIsNoVersionsFolder(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	one := versions(t, nil)
	write(t, one, map[string]string{"rulebook.json": "{}"})
	cases := map[string]struct{ from, tag, want string }{
		"a path that is itself one release": {one, "v1.2.3", "itself one release"},
		"a version it holds no folder of":   {versions(t, map[string]string{"a": "a"}), "v9.9.9", "holds no folder 9.9.9"},
		"a tag that is no version":          {versions(t, map[string]string{"a": "a"}), "latest", "no git dir"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := g.Fetch(t.Context(), c.from, c.tag)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Fetch = %v; want an error holding %q", err, c.want)
			}
		})
	}
}

// A model.Root names a folder with slashes on every system, so Sum and Discard take that form: on a
// system whose separator is a backslash they turn it to the system's own before they hold it to a clean path.
func TestASlashFormRootIsSummedAndDiscardedAsTheFolderItNames(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	dir := versions(t, map[string]string{"rulebook.json": "{}"})
	ctx := t.Context()
	root, err := g.Fetch(ctx, dir, "v1.2.3")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	slashed := model.Root(filepath.ToSlash(string(root)))
	want, err := g.Sum(ctx, root)
	if err != nil {
		t.Fatalf("Sum of the native form: %v", err)
	}
	if got, err := g.Sum(ctx, slashed); err != nil || got != want {
		t.Fatalf("Sum of %q = %q, %v; want %q", slashed, got, err, want)
	}
	if err := g.Discard(ctx, slashed); err != nil {
		t.Fatalf("Discard of %q: %v", slashed, err)
	}
	if _, err := os.Lstat(string(root)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder is still there after Discard of its slash form: %v", err)
	}
}

// TestSumIsTheTreesumDigestWithTheGitFolderLeftOut: Sum of a release folder
// is go-files' treesum digest of it, pinned here byte for byte so a content
// hash a lock names keeps matching, and a .git folder in it is left out: the
// digest is the same with one as without.
// Planted failure: the .git folder walked (Skip dropped), or another digest.
func TestSumIsTheTreesumDigestWithTheGitFolderLeftOut(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	dir := filepath.Join(resolved(t, filestest.Private(t)), "release")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"bundle.json": "{}\n", "rules/a.yaml": "a\n"})
	const want = "t2:16cac00125b05a9ea48935fa0edcf26f201b52d47f84fec48e56cab128d28d19"
	if got, err := g.Sum(t.Context(), model.Root(dir)); err != nil || got != want {
		t.Fatalf("Sum(%s) = %q, %v; want %q", dir, got, err, want)
	}
	write(t, dir, map[string]string{".git/HEAD": "ref: refs/heads/main\n", "bundle.json": "{}\n", "rules/a.yaml": "a\n"})
	if got, err := g.Sum(t.Context(), model.Root(dir)); err != nil || got != want {
		t.Errorf("Sum(%s) with a .git folder = %q, %v; want %q, the .git folder left out", dir, got, err, want)
	}
}

// TestAFolderSourceThatCannotBeLookedAtIsMarkedSo: a versions folder that was
// fetched and can no longer be looked at, itself or what is in it, is an error
// matching port.ErrSourceUnread, from the read of the cache too. Planted
// failure: either error of the look left unmarked.
func TestAFolderSourceThatCannotBeLookedAtIsMarkedSo(t *testing.T) {
	t.Parallel()
	if !testenv.KeepsModes(t) {
		return
	}
	for name, closed := range map[string]func(dir string) string{
		"the folder":           func(dir string) string { return dir },
		"the folder around it": filepath.Dir,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := newRemote(t, map[string]string{"a": "a"}).adapter(t)
			dir := versions(t, map[string]string{"a": "a"})
			if _, err := g.Fetch(t.Context(), dir, "v1.2.3"); err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			shut := closed(dir)
			if err := os.Chmod(shut, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(shut, 0o700); err != nil {
					t.Error(err)
				}
			})
			if _, err := g.Fetched(t.Context(), dir, "v1.2.3"); !errors.Is(err, port.ErrSourceUnread) || !errors.Is(err, fs.ErrPermission) {
				t.Errorf("Fetched = %v; want port.ErrSourceUnread and fs.ErrPermission", err)
			}
		})
	}
}
