package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/model"
)

// TestABuiltReleasesSourceIsItsCommitsOneParent: a built release's source tree
// is placed from the one parent of its commit, byte for byte, with a file an
// export-ignore attribute names; a commit with no parent or two is refused and
// places nothing; a tag that points elsewhere than the committed line is
// refused; a release that is not built is its own source. Risk: the
// gate's tests reading another source than the pinned release was made of.
func TestABuiltReleasesSourceIsItsCommitsOneParent(t *testing.T) {
	t.Parallel()
	program, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	gitIn(t, work, "init", "-q", "-b", "main")
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(work, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(message string) string {
		t.Helper()
		gitIn(t, work, "add", "-A")
		gitIn(t, work, "commit", "-q", "-m", message)
		return gitIn(t, work, "rev-parse", "HEAD")
	}
	write("rulebook/ids.lock", "one\ntwo")
	write(".gitattributes", "rulebook/ids.lock export-ignore\n")
	source := commit("source")
	gitIn(t, work, "rm", "-rq", "rulebook", ".gitattributes")
	write(pinned.BundleFile, "{}\n")
	built := commit("built")
	merge := gitIn(t, work, "commit-tree", "HEAD^{tree}", "-p", source, "-p", built, "-m", "two parents")
	gitIn(t, work, "branch", "merge", merge)

	rels := t.TempDir()
	gitIn(t, work, "clone", "-q", "--bare", work, filepath.Join(rels, "s.git"))
	release := func(id string, files ...string) pinned.Release {
		t.Helper()
		dir := filepath.Join(rels, "s", id)
		for _, name := range append(files, "LICENSE") {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return pinned.Release{Pin: model.Pin{Version: "1.5.0"}, Dir: dir, Releases: rels, Commit: id}
	}

	rel := release(built, pinned.BundleFile)
	if _, err := rel.Source(); err == nil || !strings.Contains(err.Error(), pinned.FetchLine) {
		t.Errorf("Source before it is placed = %v, want an error naming %q", err, pinned.FetchLine)
	}
	if err := placeSource(t.Context(), program, os.Environ(), rel); err != nil {
		t.Fatal(err)
	}
	dir, err := rel.Source()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "rulebook", "ids.lock"))
	if err != nil || string(got) != "one\ntwo" {
		t.Errorf("the placed ids.lock = %q, %v; want the source commit's", got, err)
	}

	for name, id := range map[string]string{"no parent": source, "two parents": merge} {
		rel := release(id, pinned.BundleFile)
		if err := placeSource(t.Context(), program, os.Environ(), rel); err == nil || !strings.Contains(err.Error(), "exactly one") {
			t.Errorf("%s: placeSource = %v, want a refusal", name, err)
		}
		if _, err := os.Lstat(rel.SourceDir()); err == nil {
			t.Errorf("%s: a source tree was placed", name)
		}
	}

	// the tag moves onto a second commit of the same built bytes
	again := gitIn(t, work, "commit-tree", built+"^{tree}", "-p", built, "-m", "same bytes")
	gitIn(t, work, "tag", "-a", "-m", "release", "v1.5.0", again)
	gitIn(t, work, "push", "-q", filepath.Join(rels, "s.git"), "refs/tags/v1.5.0")
	for name, line := range map[string]string{"a moved tag": built, "no line": "", "a short name": again[:12]} {
		held := rel
		held.Commit = line
		if err := holdCommit(t.Context(), program, os.Environ(), held); err == nil || !strings.Contains(err.Error(), again) || !strings.Contains(err.Error(), "v1.5.0") {
			t.Errorf("%s: holdCommit = %v, want a refusal naming the tag and its commit", name, err)
		}
	}
	held := rel
	held.Commit = again
	if err := holdCommit(t.Context(), program, os.Environ(), held); err != nil {
		t.Errorf("holdCommit of the tag's own commit = %v", err)
	}

	// what a run cut short left is not read, and is made again
	if err := os.Remove(rel.SourceWhole()); err != nil {
		t.Fatal(err)
	}
	if _, err := rel.Source(); err == nil {
		t.Error("Source of a tree that is not whole = no error")
	}
	if err := placeSource(t.Context(), program, os.Environ(), rel); err != nil {
		t.Fatal(err)
	}
	if _, err := rel.Source(); err != nil {
		t.Errorf("Source once it is made again = %v", err)
	}

	plain := release("c0ffee")
	if err := placeSource(t.Context(), program, os.Environ(), plain); err != nil {
		t.Fatal(err)
	}
	if dir, err := plain.Source(); err != nil || dir != plain.Dir {
		t.Errorf("Source of a release that is not built = %q, %v; want its own folder", dir, err)
	}
}
