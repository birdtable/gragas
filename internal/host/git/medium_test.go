package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

const theWithdrawn = "format: 1\nwithdrawn:\n  - release: 1.2.3\n    reason: broken\n    date: 2026-12-01\n"

// TestTheSameRulebookAsAGitRemoteAndAsAFolderIsOneRelease: one fixture rulebook
// served as a git repository tagged v1.2.3 and as a versions folder gives the
// same release files, the same fingerprint and the same withdrawn list through
// the Medium alone; a folder states no commit and no message.
// Planted failure: a byte of the folder's copy changed, or a withdrawn list
// that differs between the two, or a folder that reports a commit.
func TestTheSameRulebookAsAGitRemoteAndAsAFolderIsOneRelease(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	ctx := t.Context()

	story(t, w.home, w.src, "tag", "-a", "-m", contracttest.TheTagMessage, "v1.2.3")
	write(t, w.src, map[string]string{"withdrawn.yaml": theWithdrawn})
	story(t, w.home, w.src, "add", "withdrawn.yaml")
	story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "withdraw")
	dir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
	if err := os.MkdirAll(filepath.Join(dir, "1.2.3"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"withdrawn.yaml": theWithdrawn}) // write clears the folder first
	if err := os.MkdirAll(filepath.Join(dir, "1.2.3"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "1.2.3"), contracttest.TheRelease())

	fromGit, err := g.Release(ctx, w.src, "1.2.3")
	if err != nil {
		t.Fatalf("Release of the git source: %v", err)
	}
	fromDir, err := g.Release(ctx, dir, "1.2.3")
	if err != nil {
		t.Fatalf("Release of the folder: %v", err)
	}
	for p, want := range contracttest.TheRelease() {
		for name, root := range map[string]string{"git": string(fromGit.Root), "folder": string(fromDir.Root)} {
			if got, err := os.ReadFile(filepath.Join(root, p)); err != nil || string(got) != want {
				t.Errorf("%s: %s holds %q, %v; want %q", name, p, got, err, want)
			}
		}
	}
	sumGit, err := g.Sum(ctx, fromGit.Root)
	if err != nil {
		t.Fatal(err)
	}
	if sumDir, err := g.Sum(ctx, fromDir.Root); err != nil || sumDir != sumGit {
		t.Errorf("the folder's fingerprint is %q, %v; the git remote's is %q: one rulebook has one", sumDir, err, sumGit)
	}
	if fromGit.Info.Commit == "" || fromGit.Info.Message == "" || fromGit.Info.Folder {
		t.Errorf("the git release says %+v; want a commit and a message", fromGit.Info)
	}
	if !fromDir.Info.Folder || fromDir.Info.Commit != "" || fromDir.Info.Message != "" {
		t.Errorf("the folder's release says %+v; want a folder with no commit and no message", fromDir.Info)
	}
	a, err := g.Withdrawn(ctx, w.src)
	if err != nil {
		t.Fatalf("Withdrawn of the git source: %v", err)
	}
	b, err := g.Withdrawn(ctx, dir)
	if err != nil {
		t.Fatalf("Withdrawn of the folder: %v", err)
	}
	if string(a.Bytes) != theWithdrawn || string(b.Bytes) != theWithdrawn {
		t.Errorf("the withdrawn lists are %q and %q; want %q from both", a.Bytes, b.Bytes, theWithdrawn)
	}
	if held, err := g.Held(ctx, dir, "1.2.3"); err != nil || held.Root != fromDir.Root {
		t.Errorf("Held = %+v, %v; want the root Release placed", held, err)
	}
}

// TestAVersionsFolderListsItsVersionsByNumberAndNotesWhatIsNone: the versions
// of a folder are its subfolders named major.minor.patch, in number order; a
// subfolder or file named otherwise is left out with one note each, and
// withdrawn.yaml is no note.
// Planted failure: 1.10.0 sorted before 1.9.0, a non-version folder listed, or
// a left-out entry with no note.
func TestAVersionsFolderListsItsVersionsByNumberAndNotesWhatIsNone(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	dir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"withdrawn.yaml": theWithdrawn, "README": "x"}) // write clears the folder first
	for _, v := range []string{"1.10.0", "1.9.0", "1.2.3", "drafts", "v1.0.0", "1.2"} {
		if err := os.MkdirAll(filepath.Join(dir, v), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, notes, err := g.Versions(t.Context(), dir)
	if err != nil {
		t.Fatalf("Versions: %v", err)
	}
	if want := []string{"1.2.3", "1.9.0", "1.10.0"}; !slices.Equal(got, want) {
		t.Errorf("Versions = %v; want %v", got, want)
	}
	if len(notes) != 4 {
		t.Errorf("notes = %q; want one each for drafts, v1.0.0, 1.2 and README", notes)
	}
	for _, n := range notes {
		if strings.Contains(n, "withdrawn.yaml") {
			t.Errorf("note %q is about the withdrawn list, which is no version folder and no stray", n)
		}
	}
}

// TestAGitSourcesVersionsAreNotListedAndTheRefusalNamesTheForm: until the
// library lists a remote's tags, the versions of a git source are refused with
// the form that names a version.
// Planted failure: an empty list answered with no error, or a refusal that
// does not say how to name the version.
func TestAGitSourcesVersionsAreNotListedAndTheRefusalNamesTheForm(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	for _, from := range []string{w.src, "https://example.test/demo.git"} {
		v, _, err := g.Versions(t.Context(), from)
		if err == nil || v != nil || !strings.Contains(err.Error(), "gragas init --version 1.2.3") || !strings.Contains(err.Error(), "gragas upgrade --version 1.2.3") {
			t.Errorf("Versions(%s) = %v, %v; want a refusal naming init and upgrade --version", from, v, err)
		}
	}
}

// TestAFolderWithNoWithdrawnListHasNoneWithdrawn: a versions folder with no
// withdrawn.yaml answers an error matching fs.ErrNotExist, as a git tip with
// none does.
// Planted failure: empty bytes and no error, or an error that does not match.
func TestAFolderWithNoWithdrawnListHasNoneWithdrawn(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	dir := versions(t, map[string]string{"bundle.json": "{}"})
	if _, err := g.Withdrawn(t.Context(), dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Withdrawn = %v; want an error matching fs.ErrNotExist", err)
	}
}

// boundary: maxWithdrawn
// TestAFoldersWithdrawnListIsReadUpToItsCap: a withdrawn.yaml of maxWithdrawn
// bytes is read, and one byte more is refused. Planted failure: the cap taken
// out, or > made >=.
func TestAFoldersWithdrawnListIsReadUpToItsCap(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	for name, size := range map[string]int{"at": git.MaxWithdrawn, "over": git.MaxWithdrawn + 1} {
		dir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, dir, map[string]string{"withdrawn.yaml": strings.Repeat("a", size)})
		got, err := g.Withdrawn(t.Context(), dir)
		if (size <= git.MaxWithdrawn) != (err == nil) || (err == nil && len(got.Bytes) != size) {
			t.Errorf("Withdrawn of %s: %d bytes, %v; want it read only up to the cap", name, len(got.Bytes), err)
		}
	}
}

// TestAFoldersWithdrawnListThatLeadsOutOfItIsRefused: a withdrawn.yaml that is
// a link to a file outside the versions folder, or a folder named
// withdrawn.yaml, is no withdrawn list, and the bytes outside are never read.
// Planted failure: the file opened by path, with no root to hold it in.
func TestAFoldersWithdrawnListThatLeadsOutOfItIsRefused(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	outside := resolved(t, filestest.Private(t))
	write(t, outside, map[string]string{"secret.yaml": "format: 1\nwithdrawn: []\n"})
	dir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.yaml"), filepath.Join(dir, "withdrawn.yaml")); err != nil {
		t.Fatalf("a link in the versions folder: %v", err)
	}
	if got, err := g.Withdrawn(t.Context(), dir); err == nil {
		t.Errorf("Withdrawn through a link out of the folder = %q, nil; want an error", got.Bytes)
	}
	asDir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
	if err := os.MkdirAll(filepath.Join(asDir, "withdrawn.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Withdrawn(t.Context(), asDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Withdrawn of a folder named withdrawn.yaml = %v; want an error matching fs.ErrNotExist", err)
	}
}
