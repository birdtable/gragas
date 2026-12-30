package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// isNoPlainList fails the test unless err is port.ErrNoPlainList with no bytes,
// and does not match fs.ErrNotExist, which a caller takes for "none withdrawn".
func isNoPlainList(t *testing.T, what string, got model.TipFile, err error) {
	t.Helper()
	if !errors.Is(err, port.ErrNoPlainList) || errors.Is(err, fs.ErrNotExist) || len(got.Bytes) != 0 {
		t.Errorf("%s = %q, %v; want port.ErrNoPlainList, no bytes, and no error matching fs.ErrNotExist", what, got.Bytes, err)
	}
}

// TestAFoldersListThatIsALinkIsReadOrRefused: a versions folder's withdrawn.json
// that links to nothing or to a folder is port.ErrNoPlainList, also beside a
// withdrawn.yaml, and one that links to a plain file in the folder is read.
// Risk: a list that cannot be read is taken for none withdrawn.
// Planted failure: a link to nothing answered as no such file.
func TestAFoldersListThatIsALinkIsReadOrRefused(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	for name, to := range map[string]string{"nothing": "gone.json", "a folder": "1.2.3"} {
		dir := versions(t, map[string]string{"bundle.json": "{}"})
		testenv.Link(t, to, filepath.Join(dir, "withdrawn.json"))
		got, err := g.Withdrawn(t.Context(), dir)
		isNoPlainList(t, "Withdrawn of a link to "+name, got, err)
		writeFile(t, filepath.Join(dir, "withdrawn.yaml"), oldList)
		got, err = g.Withdrawn(t.Context(), dir)
		isNoPlainList(t, "Withdrawn of a link to "+name+", withdrawn.yaml beside it", got, err)
	}
	dir := versions(t, map[string]string{"bundle.json": "{}"})
	writeFile(t, filepath.Join(dir, "list.json"), theWithdrawn)
	testenv.Link(t, "list.json", filepath.Join(dir, "withdrawn.json"))
	if got, err := g.Withdrawn(t.Context(), dir); err != nil || string(got.Bytes) != theWithdrawn {
		t.Errorf("Withdrawn of a link to a plain file in the folder = %q, %v; want its bytes", got.Bytes, err)
	}
}

// TestATipsListThatIsNoPlainFileIsRefused: a git source whose tip holds a link,
// a submodule or a folder as withdrawn.json is port.ErrNoPlainList, live and,
// with the source gone, from the kept tip. A file whose name only starts so is
// none withdrawn.
// Risk: a list that cannot be read is taken for none withdrawn.
// Planted failure: any of the three answered as no file at the tip.
func TestATipsListThatIsNoPlainFileIsRefused(t *testing.T) {
	t.Parallel()
	for name, entry := range map[string]func(blob string) string{
		"a link":      func(blob string) string { return "120000," + blob + ",withdrawn.json" },
		"a submodule": func(string) string { return "160000," + strings.Repeat("ab", 20) + ",withdrawn.json" },
		"a folder":    func(blob string) string { return "100644," + blob + ",withdrawn.json/list.json" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
			g := w.adapter(t)
			blob := storyIn(t, w.home, w.src, "list.json", "hash-object", "-w", "--stdin")
			story(t, w.home, w.src, "update-index", "--add", "--cacheinfo", entry(blob))
			story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", name)
			got, err := g.Withdrawn(t.Context(), w.src)
			isNoPlainList(t, "Withdrawn live", got, err)
			w.gone(t)
			got, err = g.Withdrawn(t.Context(), w.src)
			isNoPlainList(t, "Withdrawn of the kept tip", got, err)
		})
	}
	w := newRemote(t, map[string]string{"withdrawn.json.txt": "x\n"})
	if _, err := w.adapter(t).Withdrawn(t.Context(), w.src); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Withdrawn beside withdrawn.json.txt = %v; want an error matching fs.ErrNotExist", err)
	}
}

// TestAFoldersListBehindAClosedFolderSaysThePermission: a versions folder's
// withdrawn.json that links to a file this account may not reach is an error
// that names the permission, and neither port.ErrNoPlainList nor "none
// withdrawn".
// Risk: a maintainer is told to write a list that is there.
// Planted failure: every error of a link answered as port.ErrNoPlainList.
func TestAFoldersListBehindAClosedFolderSaysThePermission(t *testing.T) {
	t.Parallel()
	if !testenv.KeepsModes(t) {
		return
	}
	g := newRemote(t, map[string]string{"a": "a"}).adapter(t)
	dir := versions(t, map[string]string{"bundle.json": "{}"})
	shut := filepath.Join(dir, "shut")
	if err := os.Mkdir(shut, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(shut, "list.json"), theWithdrawn)
	testenv.Link(t, filepath.Join("shut", "list.json"), filepath.Join(dir, "withdrawn.json"))
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(shut, 0o700); err != nil {
			t.Error(err)
		}
	})
	got, err := g.Withdrawn(t.Context(), dir)
	if !errors.Is(err, fs.ErrPermission) || errors.Is(err, port.ErrNoPlainList) || errors.Is(err, fs.ErrNotExist) || len(got.Bytes) != 0 {
		t.Errorf("Withdrawn = %q, %v; want fs.ErrPermission alone and no bytes", got.Bytes, err)
	}
}
