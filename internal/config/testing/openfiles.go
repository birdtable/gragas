package configtest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// askedFile is the file in a test's own temporary folder that says the look at
// what it leaves open is asked for, one line for each folder given to it.
const askedFile = "open-files-asked"

// NoOpenFiles fails t, when it ends, for each file or folder this process still
// holds open in one of t's temporary folders, or in one of dirs, as
// testkit.NoOpenFiles finds them: on Linux and macOS. A helper that opens a
// tree, a store or a root calls it before it registers its close, so the look
// is made after the close and before the folders go. One test is looked at once
// however many helpers ask, after the closes of them all. A close the test
// registers before the first helper asks runs after the look, which then fails
// a good test: such a test asks first. A folder given is the test's own, never
// one that parallel tests share; one removed before the look says nothing.
func NoOpenFiles(t testing.TB, dirs ...string) {
	t.Helper()
	// the folder every t.TempDir of this test is made in
	own := filepath.Dir(testenv.TempDir(t))
	folder, err := os.OpenRoot(own)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := folder.Close(); err != nil {
			t.Error(err)
		}
	}()
	list, err := folder.OpenFile(askedFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	asked := errors.Is(err, fs.ErrExist)
	if asked {
		list, err = folder.OpenFile(askedFile, os.O_WRONLY|os.O_APPEND, 0)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		if _, err := fmt.Fprintln(list, dir); err != nil {
			t.Error(err)
		}
	}
	if err := list.Close(); err != nil {
		t.Fatal(err)
	}
	if asked {
		return
	}
	t.Cleanup(func() {
		given, err := fs.ReadFile(os.DirFS(own), askedFile)
		if err != nil {
			t.Errorf("the folders to look at: %v", err)
		}
		testenv.NoOpenFiles(t, own)
		for dir := range strings.Lines(string(given)) {
			testenv.NoOpenFiles(t, strings.TrimSuffix(dir, "\n"))
		}
	})
}

// Root is dir opened as a root until t ends, when it is closed and dir is
// looked at as NoOpenFiles looks. A test opens a root by it, not by
// os.OpenRoot.
func Root(t testing.TB, dir string) *os.Root {
	t.Helper()
	NoOpenFiles(t, dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}
