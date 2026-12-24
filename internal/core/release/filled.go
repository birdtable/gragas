package release

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Filler is the part of the releases cache that holds a release by its
// fingerprint alone, whoever handed its files over.
type Filler interface {
	// Filled answers the folder of the copy filled for hash, and an error
	// matching port.ErrNotFetched when there is none.
	Filled(ctx context.Context, hash string) (model.Root, error)
	// Fill writes the files that files hands to put, and gives the copy its
	// place only when its fingerprint is hash.
	Fill(ctx context.Context, hash string, files func(put func(path string, data []byte) error) error) (model.Root, error)
}

// Fills is what a filled copy is found, made and held to its hash by.
type Fills struct {
	// Filler finds and places the copy.
	Filler Filler
	// Remote sums it.
	Remote port.Remote
	// Tree reads the copy, and the package it is made from.
	Tree port.Tree
	// Cache is the releases cache's folder, which the copy has to lie in.
	Cache string
}

// Held is the release want names as the releases cache holds it filled, held
// to every check Fetch makes. It is found by the content hash alone, so one is
// needed, and a cache with no such copy is port.ErrNotFetched. Commit is the
// word of the lock, since no tag was looked at. Nothing is removed.
func (f Fills) Held(ctx context.Context, want Want) (Fetched, error) {
	want.NeedHash = true
	if err := WantForm(want); err != nil {
		return Fetched{}, err
	}
	root, err := f.Filler.Filled(ctx, want.ContentHash)
	if err != nil {
		return Fetched{}, fmt.Errorf("the filled copy of release %s: %w", want.Version, err)
	}
	return f.verify(ctx, root, want)
}

// From is Held, once the release's files were copied into the releases cache
// from pkg, the folder of an installed package. The copy is the whole folder,
// less what a package manager and git keep at its root, and it is placed only
// when its fingerprint is the content hash of want: a package that has one
// file changed, gone or added is not taken at all. Nothing in the package is
// started, and it is never read again.
func (f Fills) From(ctx context.Context, pkg model.Root, want Want) (Fetched, error) {
	want.NeedHash = true
	if err := WantForm(want); err != nil {
		return Fetched{}, err
	}
	root, err := f.Filler.Fill(ctx, want.ContentHash, func(put func(string, []byte) error) error {
		return copyPackage(f.Tree, pkg, put)
	})
	if err != nil {
		return Fetched{}, fmt.Errorf("fill the copy of release %s from the installed package: %w", want.Version, err)
	}
	return f.verify(ctx, root, want)
}

// verify is the package's verify for a filled copy: it has no tag, so none
// states a fingerprint and none has moved.
func (f Fills) verify(ctx context.Context, root model.Root, want Want) (Fetched, error) {
	commit := want.Commit
	want.Commit = ""
	out, err := verify(ctx, f.Remote, f.Tree, f.Cache, model.Placed{Root: root}, want)
	if err != nil {
		return Fetched{}, err
	}
	out.Commit = commit
	return out, nil
}

// copyPackage hands each file of the package at pkg to put, read once and no
// further than a release file may go. Every row is judged before the first
// file is handed over.
func copyPackage(tree port.Tree, pkg model.Root, put func(string, []byte) error) error {
	files, err := packageFiles(tree, pkg)
	if err != nil {
		return err
	}
	for _, at := range files {
		data, err := tree.ReadWithin(pkg, at, MaxFile, port.AnyName)
		switch {
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, port.ErrOutside), errors.Is(err, port.ErrLinked):
			return refuse(FileChanged, "the installed package's %s changed while it was read, and none of the package is taken", cut(at))
		case err != nil:
			return fmt.Errorf("read the installed package's %s: %w", cut(at), err)
		}
		if err := put(at, data); err != nil {
			return err
		}
	}
	return nil
}

// packageFiles is the path of each file of the package at pkg that a release
// may hold. A link, a pipe or a device refuses the whole package, as a release
// holds none, and so does a file or a count of rows past what a release may
// have.
func packageFiles(tree port.Tree, pkg model.Root) ([]string, error) {
	entries, err := tree.List(pkg, "", model.Every)
	if err != nil {
		return nil, fmt.Errorf("list the installed package's files: %w", err)
	}
	var files []string
	rows := 0
	for _, e := range entries {
		if besideRelease(e.Path) {
			continue
		}
		if rows++; rows > MaxEntries {
			return nil, refuse(FileNotPlain, "the installed package holds more than the %d files and folders a release may, and none of it is taken", MaxEntries)
		}
		switch {
		case e.Special || e.Link:
			return nil, refuse(FileNotPlain, "the installed package's %s is no plain file or folder (a link, a pipe or a device), and none of the package is taken", cut(e.Path))
		case e.Dir:
		case e.Size > MaxFile:
			return nil, refuse(FileNotPlain, "the installed package's %s holds %d bytes, over the %d a release file may, and none of the package is taken", cut(e.Path), e.Size, MaxFile)
		default:
			files = append(files, e.Path)
		}
	}
	return files, nil
}

// besideRelease says whether at, a path of an installed package, is what a
// package manager or git keeps at its root and no release holds: node_modules
// or .git, or a file below one.
func besideRelease(at string) bool {
	top, _, _ := strings.Cut(at, "/")
	return top == "node_modules" || top == ".git"
}
