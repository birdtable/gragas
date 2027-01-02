package coreapi

import (
	"bytes"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// revFS is a rev's tree as an fs.FS: its files, and the folders their paths
// make.
type revFS struct{ t *revTree }

// ReadFile reads a file as the rev holds it.
func (f revFS) ReadFile(name string) ([]byte, error) {
	if _, ok := f.t.files[name]; !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return f.t.Read(f.t.root, name)
}

// Open opens a file of the rev.
func (f revFS) Open(name string) (fs.File, error) {
	b, err := f.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return &revFile{Reader: bytes.NewReader(b), entry: revEntry{name: path.Base(name)}}, nil
}

// ReadDir lists a folder of the rev.
func (f revFS) ReadDir(name string) ([]fs.DirEntry, error) {
	under := name + "/"
	if name == "." {
		under = ""
	}
	var out []fs.DirEntry
	for _, p := range f.t.paths() {
		rest, ok := strings.CutPrefix(p, under)
		if !ok {
			continue
		}
		first, _, dir := strings.Cut(rest, "/")
		out = append(out, revEntry{name: first, dir: dir})
	}
	if out == nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return slices.CompactFunc(out, func(a, b fs.DirEntry) bool { return a.Name() == b.Name() }), nil
}

// revEntry is a name of a revFS.
type revEntry struct {
	name string
	dir  bool
}

func (e revEntry) Name() string { return e.name }

func (e revEntry) IsDir() bool { return e.dir }

func (e revEntry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}
	return 0
}

func (e revEntry) Info() (fs.FileInfo, error) { return revInfo{revEntry: e}, nil }

// revInfo is what a revFS knows of a file: its name and its size.
type revInfo struct {
	revEntry
	size int64
}

func (i revInfo) Size() int64 { return i.size }

func (i revInfo) Mode() fs.FileMode { return i.Type() }

func (i revInfo) ModTime() (zero time.Time) { return zero }

func (i revInfo) Sys() any { return nil }

// revFile is an open file of a revFS.
type revFile struct {
	*bytes.Reader
	entry revEntry
}

func (f *revFile) Stat() (fs.FileInfo, error) { return revInfo{f.entry, f.Size()}, nil }

func (f *revFile) Close() error { return nil }
