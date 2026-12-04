package git

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-gitrun/gitrun"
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
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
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

// boundary: maxArchive
// TestTheArchiveCapIsGitrunsBound: maxArchive is the largest cap gitrun's
// Archive takes, so a release up to it is read, and one byte more is refused
// before git runs. Planted failure: maxArchive raised past gitrun's bound.
func TestTheArchiveCapIsGitrunsBound(t *testing.T) {
	t.Parallel()
	path, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(Config{Git: path, Home: t.TempDir(), Run: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	r, err := g.runner(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := r.Archive(t.Context(), dir, "HEAD", &b, maxArchive); err == nil || errors.Is(err, gitrun.ErrValue) {
		t.Errorf("Archive at maxArchive = %v; want the cap taken and the folder, no repository, refused", err)
	}
	if err := r.Archive(t.Context(), dir, "HEAD", &b, maxArchive+1); !errors.Is(err, gitrun.ErrValue) {
		t.Errorf("Archive at maxArchive+1 = %v; want the cap refused", err)
	}
}
