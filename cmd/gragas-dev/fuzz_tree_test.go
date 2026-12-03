package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// TestTheFuzzTargetsAreListedByPackageFromTheTreesListing holds fuzzTargets, now read through
// host/fs's Tree.List: every Fuzz function of a _test.go file under cmd and internal, nested
// folders among them, named by its package's ./ path, sorted, and none from a file that is no test
// or from a folder beside cmd and internal.
// Risk: a listing that names a package by another path than go test takes, or drops a nested one.
func TestTheFuzzTargetsAreListedByPackageFromTheTreesListing(t *testing.T) {
	t.Parallel()
	dir := fuzzRepo(t)
	put(t, dir, "internal/b/deep/d_test.go", "package deep\n\nfunc FuzzSix(f *testing.F) {}\n")
	put(t, dir, "tools/t/t_test.go", "package t\n\nfunc FuzzOutside(f *testing.F) {}\n")
	got, err := fuzzTargets(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []fuzzTarget{
		{"FuzzFive", "./cmd/c"}, {"FuzzFour", "./cmd/c"},
		{"FuzzOne", "./internal/a"}, {"FuzzTwo", "./internal/a"},
		{"FuzzThree", "./internal/b"}, {"FuzzSix", "./internal/b/deep"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("fuzzTargets: %v, want %v", got, want)
	}
}

// TestAFolderWithNoCmdHoldsTheTargetsOfInternal: a cmd that is not there holds no target, and is
// no error, as the walk before it said.
// Risk: a tree without cmd/ that fails the fuzz step in place of fuzzing internal/.
func TestAFolderWithNoCmdHoldsTheTargetsOfInternal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "internal/a/a_test.go", "package a\n\nfunc FuzzOne(f *testing.F) {}\n")
	got, err := fuzzTargets(dir)
	if want := []fuzzTarget{{"FuzzOne", "./internal/a"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("no cmd/: %v, %v; want %v", got, err, want)
	}
}

// TestATestFileThatIsALinkIsRefused: a _test.go name that is a link is refused by its path, never
// read through, so no target is read from a file outside the tree.
// Risk: a walk that follows a link out of the tree and fuzzes what it leads to.
func TestATestFileThatIsALinkIsRefused(t *testing.T) {
	t.Parallel()
	dir := fuzzRepo(t)
	outside := t.TempDir()
	put(t, outside, "x.go", "package x\n")
	root, err := os.OpenRoot(filepath.Join(dir, "internal", "a"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	if err := confine.LinkFolder(root, outside, "linked_test.go"); err != nil {
		t.Fatal(err)
	}
	got, err := fuzzTargets(dir)
	if err == nil || !strings.Contains(err.Error(), "internal/a/linked_test.go is not a regular file") {
		t.Errorf("a link named as a test file: %v, %v; want it refused by its path", got, err)
	}
}
