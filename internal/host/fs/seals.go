package fs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/birdtable/gragas/internal/model"
)

// sealsFolder is the folder of the state folder the digests lie in, one file
// each, at the name of the cache file it is the digest of.
const sealsFolder = "kept"

// Seals is the adapter of port.Seals: one file a digest, under the state
// folder. Tree is the Tree that opens the state folder. Dir is the state
// folder, Mounts the configured mounts its walks trust and Roots the folders a
// clone carries, each as the Lock's.
type Seals struct {
	Tree   *Tree
	Dir    string
	Mounts []string
	Roots  func() ([]string, error)
}

// sealAt is where the digest of the cache file name lies in the state folder,
// slash-separated.
func sealAt(name string) (string, error) {
	if name == "." || !fs.ValidPath(name) {
		return "", fmt.Errorf("%q names no file of the cache folder: %w", name, fs.ErrInvalid)
	}
	return path.Join(sealsFolder, name), nil
}

// apart judges where the state folder lies, before anything is read or made
// there, and answers the folders to hold it apart from.
func (s Seals) apart() ([]string, error) {
	if s.Dir == "" {
		return nil, errors.New("the digests of the kept files have no state folder")
	}
	return runApart(s.Dir, s.Roots)
}

// there is whether the state folder is there, judged as every read of it is.
func (s Seals) there() (bool, error) {
	if _, err := s.apart(); err != nil {
		return false, err
	}
	if _, err := os.Lstat(s.Dir); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("look at the state folder: %w", err)
	}
	if err := stateFolder(s.Dir, s.Mounts); err != nil {
		return false, err
	}
	return true, nil
}

// Seal replaces the file of name's digest whole, in a state folder made
// private to this account where it is missing.
func (s Seals) Seal(name string, d model.Digest) error {
	fail := func(err error) error { return fmt.Errorf("keep the digest of %s: %w", name, err) }
	at, err := sealAt(name)
	if err != nil {
		return fail(err)
	}
	if !d.Formed() {
		return fail(fmt.Errorf("%q is not of the form sha256:<64 hex>: %w", d, fs.ErrInvalid))
	}
	apart, err := s.apart()
	if err != nil {
		return fail(err)
	}
	if err := privateDirApart(s.Dir, s.Mounts, apart); err != nil {
		return fail(err)
	}
	state, err := s.Tree.Open(s.Dir)
	if err != nil {
		return fail(err)
	}
	if err := (Writer{Tree: s.Tree}).Replace(state, at, []byte(d)); err != nil {
		return fail(err)
	}
	return nil
}

// Sealed reads the file of name's digest by the owned read, which follows no
// link at it.
func (s Seals) Sealed(name string) (model.Digest, error) {
	fail := func(err error) (model.Digest, error) {
		return "", fmt.Errorf("read the digest of %s: %w", name, err)
	}
	at, err := sealAt(name)
	if err != nil {
		return fail(err)
	}
	ok, err := s.there()
	if err != nil {
		return fail(err)
	}
	if !ok {
		return fail(fs.ErrNotExist)
	}
	data, err := s.Tree.ReadOwned(filepath.Join(s.Dir, filepath.FromSlash(at)))
	if err != nil {
		return fail(err)
	}
	d := model.Digest(data)
	if !d.Formed() {
		return fail(errors.New("the file that holds it holds no digest"))
	}
	return d, nil
}

// KeepOnly removes each digest file whose name is not in names.
func (s Seals) KeepOnly(names []string) error {
	fail := func(err error) error { return fmt.Errorf("forget the digests of files no longer kept: %w", err) }
	keep := make(map[string]bool, len(names))
	for _, name := range names {
		at, err := sealAt(name)
		if err != nil {
			return fail(err)
		}
		keep[at] = true
	}
	ok, err := s.there()
	if err != nil {
		return fail(err)
	}
	if !ok {
		return nil
	}
	state, err := s.Tree.Open(s.Dir)
	if err != nil {
		return fail(err)
	}
	held, err := s.Tree.List(state, sealsFolder, model.Every)
	if err != nil {
		return fail(err)
	}
	for _, e := range held {
		if e.Dir || keep[e.Path] {
			continue
		}
		if err := (Writer{Tree: s.Tree}).Remove(state, e.Path); err != nil {
			return fail(err)
		}
	}
	return nil
}
