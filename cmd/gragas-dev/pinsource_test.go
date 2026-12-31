package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	testenv "github.com/birdtable/go-testkit"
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
	work := testenv.TempDir(t)
	gitIn(t, work, "init", "-q", "-b", "main")
	still := func(dir string) {
		t.Helper()
		// no git in the background writes in a folder being removed
		gittest.SetConfig(t, dir, "gc.auto", "0")
		gittest.SetConfig(t, dir, "maintenance.auto", "false")
	}
	still(work)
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
	write("rulebook.json", "{}\n")
	built := commit("built")
	merge := gitIn(t, work, "commit-tree", "HEAD^{tree}", "-p", source, "-p", built, "-m", "two parents")
	gitIn(t, work, "branch", "merge", merge)

	rels := testenv.TempDir(t)
	gitIn(t, work, "clone", "-q", "--bare", work, filepath.Join(rels, "s.git"))
	gittest.SetConfig(t, filepath.Join(rels, "s.git"), "gc.auto", "0")
	gittest.SetConfig(t, filepath.Join(rels, "s.git"), "maintenance.auto", "false")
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

	rel := release(built, "rulebook.json")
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
		rel := release(id, "rulebook.json")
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

	placedAgain(t, program, rel)

	plain := release("c0ffee")
	if err := placeSource(t.Context(), program, os.Environ(), plain); err != nil {
		t.Fatal(err)
	}
	if dir, err := plain.Source(); err != nil || dir != plain.Dir {
		t.Errorf("Source of a release that is not built = %q, %v; want its own folder", dir, err)
	}
}

// placedAgain: a file changed after it was placed is not read, and the next
// placing makes the tree again.
func placedAgain(t *testing.T, program string, rel pinned.Release) {
	t.Helper()
	changed := filepath.Join(rel.SourceDir(), "rulebook", "ids.lock")
	if err := os.WriteFile(changed, []byte("three"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := rel.Source(); err == nil {
		t.Error("Source of a changed tree = no error")
	}
	if err := placeSource(t.Context(), program, os.Environ(), rel); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(changed); err != nil || string(got) != "one\ntwo" {
		t.Errorf("ids.lock once placed again = %q, %v", got, err)
	}
}

// TestPinPlaceHoldsTheTagToTheCommittedLine: pin-place itself, over a
// repository made in the test, refuses a tag that is not on the committed line
// and places the source of one that is. Risk: a pin-place that no longer asks.
func TestPinPlaceHoldsTheTagToTheCommittedLine(t *testing.T) {
	t.Parallel()
	work, root := testenv.TempDir(t), testenv.TempDir(t)
	gitIn(t, root, "init", "-q")
	gittest.SetConfig(t, root, "gc.auto", "0")
	gittest.SetConfig(t, root, "maintenance.auto", "false")
	gitIn(t, work, "init", "-q", "-b", "main")
	gittest.SetConfig(t, work, "gc.auto", "0")
	gittest.SetConfig(t, work, "maintenance.auto", "false")
	commit := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		gitIn(t, work, "add", "-A")
		gitIn(t, work, "commit", "-q", "-m", name)
	}
	commit("source.yaml", "name: book\n")
	gitIn(t, work, "rm", "-q", "source.yaml")
	commit("rulebook.json", `{"version":"1.5.0"}`+"\n")
	gitIn(t, work, "tag", "-a", "-m", "release", "v1.5.0")
	built := gitIn(t, work, "rev-parse", "HEAD")

	// the releases folder is the clone's own, whatever the run names
	// git is handed what it needs to start, by name, and no more
	env := shapesEnv(t, []string{pinned.ReleasesVar + "="})
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(pinned.PinFile, onePin(`"name":"book","source":`+strconv.Quote(filepath.ToSlash(work))+`,"version":"1.5.0"`, `"part:go"`))

	// a first placing prints the line to write, keeps nothing and is red
	var o, e bytes.Buffer
	if code := runPinPlace(t.Context(), env, []string{"-C", root}, &o, &e); code != exitFailed || !strings.Contains(e.String(), pinned.FingerprintFile) {
		t.Errorf("pin-place with no %s = %d, %q %q; want a failure naming it", pinned.FingerprintFile, code, o.String(), e.String())
	}
	got, _, err := pinPlace(t.Context(), root, env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.String(), got.Sum) {
		t.Errorf("pin-place says %q; want the fingerprint %s", e.String(), got.Sum)
	}
	write(pinned.FingerprintFile, "one\n")
	if _, _, err := pinPlace(t.Context(), root, env); err == nil || !strings.Contains(err.Error(), pinned.FingerprintFile) {
		t.Errorf("pinPlace with no digest in the file = %v, want a refusal naming it", err)
	}
	write(pinned.FingerprintFile, "t2:"+strings.Repeat("0", 64)+"\n")
	if _, _, err := pinPlace(t.Context(), root, env); err == nil || !strings.Contains(err.Error(), got.Sum) {
		t.Errorf("pinPlace at another hash = %v, want a refusal naming %s", err, got.Sum)
	}
	if kept, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(pinned.Releases), "*", "*", "rulebook.json")); len(kept) != 0 {
		t.Errorf("kept %v off the file's hash", kept)
	}
	write(pinned.FingerprintFile, got.Sum+"\n")

	write(pinned.CommitFile, strings.Repeat("0", 40)+"\n")
	if _, _, err := pinPlace(t.Context(), root, env); err == nil || !strings.Contains(err.Error(), pinned.CommitFile) || !strings.Contains(err.Error(), built) {
		t.Errorf("pinPlace with another commit named = %v, want a refusal", err)
	}
	write(pinned.CommitFile, built+"\n")
	if _, _, err := pinPlace(t.Context(), root, env); err != nil {
		t.Fatal(err)
	}
	rel, err := pinned.Book(root, env)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := rel.Source()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "source.yaml")); err != nil {
		t.Errorf("the placed source: %v", err)
	}
}
