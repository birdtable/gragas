package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/trust/trusttest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"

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

// TestAFolderNameIsQuotedInItsNote: a versions folder's entry that names no
// version is noted with its name quoted, as a tag's is, so a name holding an
// ESC or a bidi control prints escaped and cannot move the cursor or turn the
// note's text around on a terminal. The bidi name is read from the disk. The
// ESC name is given as an entry, since Windows lets no folder have it.
// Planted failure: the name printed with %s, unquoted.
func TestAFolderNameIsQuotedInItsNote(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	dir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"withdrawn.yaml": theWithdrawn})
	for _, v := range []string{"1.2.3", "drafts" + bidi + "3.2.1"} {
		if err := os.MkdirAll(filepath.Join(dir, v), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, notes, err := w.adapter(t).Versions(t.Context(), dir)
	if err != nil || !slices.Equal(got, []string{"1.2.3"}) {
		t.Fatalf("Versions(%s) = %v, %v; want [1.2.3]", dir, got, err)
	}
	entries, err := fs.ReadDir(fstest.MapFS{"clear\x1b[2J": {Mode: fs.ModeDir}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	versions, noted := git.FolderVersions(entries)
	if len(versions) != 0 {
		t.Errorf("the versions of a folder named with an ESC = %q; want none", versions)
	}
	notes = append(notes, noted...)
	for _, want := range []string{`"clear\x1b[2J" is no version folder`, `"drafts\u202e3.2.1" is no version folder`} {
		if !slices.ContainsFunc(notes, func(n string) bool { return strings.HasPrefix(n, want) }) {
			t.Errorf("notes = %q; want one beginning %s", notes, want)
		}
	}
	if len(notes) != 2 {
		t.Errorf("notes = %q; want two, one for each folder that names no version", notes)
	}
	for _, n := range notes {
		if strings.ContainsAny(n, bidi+"\x1b") {
			t.Errorf("note %q holds a control unescaped", n)
		}
	}
}

// bidi is U+202E, the right-to-left override.
const bidi = "\u202e"

// TestAGitSourceAndAFolderGiveTheSameVersions: the same versions served as a
// versions folder and as a git source at a path tagged v and each version
// are one list, in number order; a tag that names no version is left out
// with one note each, as a folder that names none is.
// Planted failure: the tags listed in name order, so 1.10.0 before 1.9.0, a
// tag that names no version listed, a version tag dropped, or a tag left out
// with no note.
func TestAGitSourceAndAFolderGiveTheSameVersions(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	dir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"withdrawn.yaml": theWithdrawn})
	for _, v := range []string{"1.10.0", "1.9.0", "1.2.3", "drafts"} {
		if err := os.MkdirAll(filepath.Join(dir, v), 0o700); err != nil {
			t.Fatal(err)
		}
		story(t, w.home, w.src, "tag", "v"+v)
	}
	// the fixture's own tags, v1 and light, name no version
	folder, folderNotes, err := g.Versions(t.Context(), dir)
	if err != nil {
		t.Fatalf("Versions of the folder: %v", err)
	}
	tags, tagNotes, err := g.Versions(t.Context(), w.src)
	if err != nil {
		t.Fatalf("Versions of the git source: %v", err)
	}
	if want := []string{"1.2.3", "1.9.0", "1.10.0"}; !slices.Equal(folder, want) || !slices.Equal(tags, folder) {
		t.Errorf("Versions: the folder's %v, the git source's %v; want both %v", folder, tags, want)
	}
	if len(folderNotes) != 1 || !strings.HasPrefix(folderNotes[0], `"drafts" is no version folder`) {
		t.Errorf("the folder's notes = %q; want one, for drafts, named quoted", folderNotes)
	}
	for _, name := range []string{"vdrafts", "v1", "light"} {
		if !slices.ContainsFunc(tagNotes, func(n string) bool { return strings.Contains(n, "the tag "+strconv.Quote(name)+" ") }) {
			t.Errorf("the git source's notes = %q; want one for the tag %s", tagNotes, name)
		}
	}
	if len(tagNotes) != 3 {
		t.Errorf("the git source's notes = %q; want three, for vdrafts, v1 and light", tagNotes)
	}
}

// TestAGitSourceWithNoVersionTagHasNoVersions: a git source whose tags name
// no version answers an empty list and a note for each, never an error.
// Planted failure: a source with no version answered as an error, or a tag
// that names none listed.
func TestAGitSourceWithNoVersionTagHasNoVersions(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	got, notes, err := w.adapter(t).Versions(t.Context(), w.src)
	if err != nil || len(got) != 0 || len(notes) != 2 {
		t.Errorf("Versions = %v, %q, %v; want none, with a note for v1 and light", got, notes, err)
	}
}

// TestAGitSourcesVersionsAreListedOnlyFromItsHeldGitDir: a git source at a
// path is held as a fetch holds it before its tags are listed, so a git dir
// another account can write is refused, naming it, and git never runs.
// Planted failure: the tags listed with no hold, or the hold's refusal lost.
func TestAGitSourcesVersionsAreListedOnlyFromItsHeldGitDir(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	story(t, w.home, w.src, "tag", "v1.2.3")
	gitDir := filepath.Join(w.src, ".git")
	trusttest.Loosen(t, gitDir, trusttest.OthersWrite)
	g := w.adapter(t)
	got, _, err := g.Versions(t.Context(), w.src)
	if rf, ok := errors.AsType[*git.Refused](err); !ok || got != nil || !strings.Contains(rf.Observed(), git.Walked(t, gitDir, git.WalkGitDir)) {
		t.Errorf("Versions(%s) = %v, %v; want refused, naming its git dir", w.src, got, err)
	}
	if len(g.Ran()) != 0 {
		t.Errorf("Versions(%s) ran %q", w.src, ran(g))
	}
}

// TestABareGitSourceListsItsOwnTagsByItsGitDir: a bare repository at a path
// is listed by its git dir, as its work tree is, and a tag the bare
// repository alone holds is in its list alone, so the list is its own.
// Planted failure: a bare repository read by Tags (git's
// safe.bareRepository=explicit refuses it), or refused before it is read.
func TestABareGitSourceListsItsOwnTagsByItsGitDir(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	story(t, w.home, w.src, "tag", "v1.2.3")
	bare := filepath.Join(w.base, "bare.git")
	gitIn(t, w.home, w.base, "clone", "-q", "--bare", w.src, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	gitIn(t, w.home, bare, "tag", "v1.9.0", "v1.2.3")
	g := w.adapter(t)
	got, notes, err := g.Versions(t.Context(), bare)
	if want := []string{"1.2.3", "1.9.0"}; err != nil || !slices.Equal(got, want) || len(notes) != 2 {
		t.Errorf("Versions(%s) = %v, %q, %v; want %v, with a note for v1 and light", bare, got, notes, err, want)
	}
	// the control: the work tree it was cloned from holds no v1.9.0
	if got, _, err := g.Versions(t.Context(), w.src); err != nil || !slices.Equal(got, []string{"1.2.3"}) {
		t.Errorf("Versions(%s) = %v, %v; want [1.2.3]", w.src, got, err)
	}
}

// TestAGitSourceInSlashFormListsTheTagsItsOwnFormDoes: a pin writes a path in
// slash form, and the versions of a git source named so are the ones this
// system's own form of the path lists, for a work tree and for a bare
// repository. Planted failure: the path as it was given handed to the hold of
// the git dir, red where the system's separator is not the slash.
func TestAGitSourceInSlashFormListsTheTagsItsOwnFormDoes(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	story(t, w.home, w.src, "tag", "v1.2.3")
	bare := filepath.Join(w.base, "bare.git")
	gitIn(t, w.home, w.base, "clone", "-q", "--bare", w.src, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	g := w.adapter(t)
	for _, source := range []string{w.src, bare} {
		slash := filepath.ToSlash(source)
		if got, _, err := g.Versions(t.Context(), slash); err != nil || !slices.Equal(got, []string{"1.2.3"}) {
			t.Errorf("Versions(%s) = %v, %v; want [1.2.3], as %s lists", slash, got, err, source)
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
	testenv.Link(t, filepath.Join(outside, "secret.yaml"), filepath.Join(dir, "withdrawn.yaml"))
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

// TestAVersionThatIsNoReleaseIsLeftOutOfAFolderAndAGitSource: a folder or a
// tag that names a semantic version with a prerelease or build part, a zero
// before a digit or a number past 64 bits names no release, so a versions
// folder and a git source both leave it out with one note each, by the one
// reading model.ParseReleaseVersion gives.
// Planted failure: the prerelease and build check dropped from that reading,
// so 1.2.3-rc.1 and 1.2.3+build.5, which the old reading here refused, are
// listed.
func TestAVersionThatIsNoReleaseIsLeftOutOfAFolderAndAGitSource(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	dir := filepath.Join(resolved(t, filestest.Private(t)), "versions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	none := []string{"1.2.3-rc.1", "1.2.3+build.5", "01.2.4", "18446744073709551616.0.0"}
	for _, v := range append([]string{"1.2.3"}, none...) {
		if err := os.MkdirAll(filepath.Join(dir, v), 0o700); err != nil {
			t.Fatal(err)
		}
		story(t, w.home, w.src, "tag", "v"+v)
	}
	folder, folderNotes, err := g.Versions(t.Context(), dir)
	if err != nil {
		t.Fatalf("Versions of the folder: %v", err)
	}
	tags, tagNotes, err := g.Versions(t.Context(), w.src)
	if err != nil {
		t.Fatalf("Versions of the git source: %v", err)
	}
	if want := []string{"1.2.3"}; !slices.Equal(folder, want) || !slices.Equal(tags, want) {
		t.Errorf("Versions: the folder's %v, the git source's %v; want both %v", folder, tags, want)
	}
	for _, v := range none {
		if !slices.ContainsFunc(folderNotes, func(n string) bool { return strings.HasPrefix(n, strconv.Quote(v)+" ") }) {
			t.Errorf("the folder's notes = %q; want one for %s", folderNotes, v)
		}
		if !slices.ContainsFunc(tagNotes, func(n string) bool { return strings.Contains(n, "the tag "+strconv.Quote("v"+v)+" ") }) {
			t.Errorf("the git source's notes = %q; want one for the tag v%s", tagNotes, v)
		}
	}
}
