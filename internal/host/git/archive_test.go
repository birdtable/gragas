package git

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitrun"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// tarOf is a tar of hs, each regular file's content its name's bytes
// repeated to its size, after git's pax header of a commit, as git archive
// writes one.
func tarOf(t *testing.T, hs ...tar.Header) []byte {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	all := append([]tar.Header{{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": "c0ffee"}}}, hs...)
	for _, h := range all {
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write(bytes.Repeat([]byte("x"), int(h.Size))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// placing is a fresh root and an adapter to place a tar into it.
func placing(t *testing.T) (*Git, *os.Root, string) {
	t.Helper()
	g, err := New(Config{Run: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	dir := testenv.TempDir(t)
	root := configtest.Root(t, dir)
	return g, root, dir
}

func reg(name string, size int64) tar.Header {
	return tar.Header{Typeflag: tar.TypeReg, Name: name, Size: size}
}

// The tar of a listing is placed as it is: each folder made, each file at
// its size, git's pax header read past.
func TestPlaceTarWritesTheListedFiles(t *testing.T) {
	g, root, dir := placing(t)
	files := []entry{{path: "a.yaml", size: 3}, {path: "bin/run", size: 5, exec: true}}
	data := tarOf(t, tar.Header{Typeflag: tar.TypeDir, Name: "bin/"}, reg("a.yaml", 3), reg("bin/run", 5))
	if err := g.placeTar(root, bytes.NewReader(data), files); err != nil {
		t.Fatalf("placeTar = %v", err)
	}
	for _, f := range files {
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(f.path)))
		if err != nil || info.Size() != f.size || !info.Mode().IsRegular() {
			t.Errorf("%s: %v, %v; want a regular file of %d bytes", f.path, info, err, f.size)
		}
	}
}

// Every entry the ruling names is refused, and nothing outside the root is
// written. Planted failures: each check of placeTar taken out in turn.
func TestPlaceTarRefusesWhatIsNotTheTree(t *testing.T) {
	listed := []entry{{path: "a.yaml", size: 3}}
	for _, c := range []struct {
		name  string
		files []entry
		hs    []tar.Header
	}{
		{"an absolute path", []entry{{path: "/a.yaml", size: 3}}, []tar.Header{reg("/a.yaml", 3)}},
		{"a climb", []entry{{path: "../a.yaml", size: 3}}, []tar.Header{reg("../a.yaml", 3)}},
		{"a climb inside", []entry{{path: "d/../../a.yaml", size: 3}}, []tar.Header{reg("d/../../a.yaml", 3)}},
		{"a folder that climbs", listed, []tar.Header{{Typeflag: tar.TypeDir, Name: "../d/"}, reg("a.yaml", 3)}},
		{"a symbolic link", listed, []tar.Header{reg("a.yaml", 3), {Typeflag: tar.TypeSymlink, Name: "ln", Linkname: "a.yaml"}}},
		{"a hard link", listed, []tar.Header{reg("a.yaml", 3), {Typeflag: tar.TypeLink, Name: "hl", Linkname: "a.yaml"}}},
		{"a fifo", listed, []tar.Header{reg("a.yaml", 3), {Typeflag: tar.TypeFifo, Name: "p"}}},
		{"a device", listed, []tar.Header{reg("a.yaml", 3), {Typeflag: tar.TypeChar, Name: "c"}}},
		{"a file the tree does not list", listed, []tar.Header{reg("a.yaml", 3), reg("b.yaml", 1)}},
		{"a file twice", listed, []tar.Header{reg("a.yaml", 3), reg("a.yaml", 3)}},
		{"a listed file left out", []entry{{path: "a.yaml", size: 3}, {path: "b.yaml", size: 1}}, []tar.Header{reg("a.yaml", 3)}},
		{"another size", listed, []tar.Header{reg("a.yaml", 4)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			g, root, dir := placing(t)
			err := g.placeTar(root, bytes.NewReader(tarOf(t, c.hs...)), c.files)
			if _, ok := errors.AsType[*Refused](err); !ok {
				t.Fatalf("placeTar = %v, not a *Refused", err)
			}
			if _, err := os.Lstat(filepath.Join(filepath.Dir(dir), "a.yaml")); err == nil {
				t.Errorf("placeTar wrote a.yaml outside its root")
			}
		})
	}
}

// TestThePlacedFilesAreTheListedObjects: once a release's files are placed,
// each must be the object the listing names, in the listing's order and
// whatever the name's case or spaces; another object is refused by its
// name. A list past the 4 MiB a run of git may print is handed to git whole,
// so its last file is held too. An answer past the verb's cap is gitrun's
// error for it, and one git ends early is an error, never a part taken for the
// whole. Planted failure: the comparison of the names taken out of holdPlaced.
func TestThePlacedFilesAreTheListedObjects(t *testing.T) {
	path, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(Config{Git: path, Home: testenv.TempDir(t), Run: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	w, err := newWork(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.done(w, &err) })
	repo := testenv.TempDir(t)
	if err := g.cache(t.Context(), repo, w); err != nil {
		t.Fatal(err)
	}
	// git's names for the blobs "one\n" and "two\n"
	one, two := value{text: "5626abf0f72e58d7a153368ba57db4c673c0e171"}, value{text: "f719efd430d52bcfc8566a43b2eb655688d38871"}
	files := []entry{{path: "B b.yaml", size: 4, oid: one}, {path: "a.yaml", size: 4, oid: two}, {path: "d/c.yaml", size: 4, oid: one, exec: true}}
	placed := func(t *testing.T, last string) string {
		t.Helper()
		_, root, dir := placing(t)
		for i, content := range []string{"one\n", "two\n", last} {
			if err := g.writeEntry(root, filepath.FromSlash(files[i].path), files[i].exec, strings.NewReader(content), files[i].size); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	t.Run("the listed objects are held", func(t *testing.T) {
		if err := g.holdPlaced(t.Context(), w, repo, placed(t, "one\n"), files); err != nil {
			t.Errorf("holdPlaced = %v", err)
		}
	})
	t.Run("another object is refused by its name", func(t *testing.T) {
		err := g.holdPlaced(t.Context(), w, repo, placed(t, "six\n"), files)
		if _, ok := errors.AsType[*Refused](err); !ok || !strings.Contains(err.Error(), "d/c.yaml") {
			t.Errorf("holdPlaced = %v; want a *Refused that names d/c.yaml", err)
		}
	})
	t.Run("a long list is held to its last file", func(t *testing.T) {
		_, root, dir := placing(t)
		// a path of 240 bytes, which every system's git opens, so few files fill the list
		long := entry{path: strings.Repeat("a", max(1, 240-len(dir)-1)), size: 4, oid: one}
		last := entry{path: "last.yaml", size: 4, oid: one}
		for path, content := range map[string]string{long.path: "one\n", last.path: "two\n"} {
			if err := g.writeEntry(root, path, false, strings.NewReader(content), 4); err != nil {
				t.Fatal(err)
			}
		}
		many := slices.Repeat([]entry{long}, maxListing/len(filepath.Join(dir, long.path))+1)
		err := g.holdPlaced(t.Context(), w, repo, dir, append(many, last))
		if _, ok := errors.AsType[*Refused](err); !ok || !strings.Contains(err.Error(), last.path) {
			t.Errorf("holdPlaced of %d files = %v; want a *Refused that names %s", len(many)+1, err, last.path)
		}
	})
	t.Run("an answer past the cap is gitrun's error", func(t *testing.T) {
		v := verbPlaced()
		v.v.Max = len(one.text + "\n")
		path := filepath.Join(placed(t, "one\n"), files[0].path) + "\n"
		if out, err := g.run(t.Context(), repo, v, input{stdin: []byte(path), hooks: w.hooks}); err != nil || string(out) != one.text+"\n" {
			t.Errorf("an answer at the cap = %q, %v", out, err)
		}
		if out, err := g.run(t.Context(), repo, v, input{stdin: []byte(path + path), hooks: w.hooks}); !errors.Is(err, gitrun.ErrPastCap) || out != nil {
			t.Errorf("an answer past the cap = %q, %v; want gitrun.ErrPastCap alone", out, err)
		}
	})
	t.Run("an answer git ends early is an error", func(t *testing.T) {
		err := g.holdPlaced(t.Context(), w, repo, placed(t, "one\n"), append(slices.Clone(files), entry{path: "gone.yaml", size: 4, oid: one}))
		if _, ok := errors.AsType[*Failed](err); !ok {
			t.Errorf("holdPlaced with a file gone = %v; want a *Failed", err)
		}
	})
	t.Run("no file is held and nothing runs", func(t *testing.T) {
		if err := g.holdPlaced(t.Context(), w, filepath.Join(repo, "none"), "", nil); err != nil {
			t.Errorf("holdPlaced = %v", err)
		}
	})
}

// boundary: releaseBytes
// TestAListingPastTheMostAReleaseHoldsIsRefusedBeforeItsTar: files of
// releaseBytes together, and releaseEntries files, are read. One byte or one
// file more is refused before a place is made or git runs, with what the
// release holds, the bound and a next step about size. Planted failures:
// archiveFiles without withinRelease; the sum without its stop, which passes
// an int64.
func TestAListingPastTheMostAReleaseHoldsIsRefusedBeforeItsTar(t *testing.T) {
	t.Parallel()
	g, root, _ := placing(t)
	half := entry{path: "a", size: releaseBytes / 2}
	for _, at := range [][]entry{{half, half}, make([]entry, releaseEntries)} {
		if err := withinRelease(at); err != nil {
			t.Errorf("withinRelease at the bound = %v", err)
		}
	}
	// Ten sizes of 18 digits pass an int64.
	huge := slices.Repeat([]entry{{path: "h", size: 999_999_999_999_999_999}}, 10)
	for _, c := range []struct {
		files []entry
		says  string
	}{
		{[]entry{half, half, {path: "b", size: 1}}, "holds 268435457 bytes of files, more than the 256 MiB"},
		{huge, "holds 9223372036854775807 bytes of files, more than the 256 MiB"},
		{make([]entry, releaseEntries+1), "holds 20001 files, more than the 20000"},
	} {
		err := g.archiveFiles(t.Context(), work{}, "", value{}, root, c.files)
		r, ok := errors.AsType[*Refused](err)
		if !ok || !strings.Contains(err.Error(), c.says) || !strings.Contains(r.Hint(), "tag a release that holds less") {
			t.Errorf("archiveFiles = %v; want the refusal that %s, with a next step about size", err, c.says)
		}
	}
}

// TestTheHashOfEveryPlacedFileHasTheLongDeadline: one git run reads every
// file of a release, up to releaseBytes, so it is not held to the short
// deadline of a read.
func TestTheHashOfEveryPlacedFileHasTheLongDeadline(t *testing.T) {
	t.Parallel()
	if !verbPlaced().v.Long {
		t.Error("placed-files has the short deadline")
	}
}
