package release

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Filled is the copy of the release want names that the releases cache holds
// by its fingerprint alone, as Fill made it. It needs a content hash, and a
// cache with no such copy is port.ErrNotFetched. The copy is answered as it is
// found: Held and Fetch hold it to its hash.
func Filled(ctx context.Context, medium port.Medium, want Want) (model.Placed, error) {
	want.NeedHash = true
	if err := WantForm(want); err != nil {
		return model.Placed{}, err
	}
	root, err := medium.Filled(ctx, want.ContentHash)
	if err != nil {
		return model.Placed{}, fmt.Errorf("the filled copy of release %s: %w", want.Version, err)
	}
	return model.Placed{Root: root, Filled: true}, nil
}

// Fill is Filled, once the release's files were copied into the releases cache
// from pkg, the folder of an installed package. The copy is the whole folder,
// less what a package manager and git keep at its root, and it is placed only
// when its fingerprint is the content hash of want: a package that has one
// file changed, gone or added is not taken at all. Nothing in the package is
// started, and it is never read again.
func Fill(ctx context.Context, medium port.Medium, tree port.Tree, pkg model.Root, want Want) (model.Placed, error) {
	want.NeedHash = true
	if err := WantForm(want); err != nil {
		return model.Placed{}, err
	}
	root, err := medium.Fill(ctx, want.ContentHash, func(put func(string, []byte) error) error {
		return copyPackage(tree, pkg, put)
	})
	if err != nil {
		return model.Placed{}, fmt.Errorf("fill the copy of release %s from the installed package: %w", want.Version, err)
	}
	return model.Placed{Root: root, Filled: true}, nil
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
		data, err := packageFile(tree, pkg, at)
		if err != nil {
			return err
		}
		if err := put(at, data); err != nil {
			return err
		}
	}
	return nil
}

// packageFile is the bytes of the file at of the package at pkg, no more than a
// release file may hold.
func packageFile(tree port.Tree, pkg model.Root, at string) ([]byte, error) {
	data, err := tree.ReadWithin(pkg, at, MaxFile, port.AnyName)
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, port.ErrOutside), errors.Is(err, port.ErrLinked):
		return nil, refuse(FileChanged, "the installed package's %s changed while it was read, and none of the package is taken", cut(at))
	case err != nil:
		return nil, fmt.Errorf("read the installed package's %s: %w", cut(at), err)
	}
	return data, nil
}

// PackageDiffers is why the package at pkg is not the release that held lists,
// each file's path with the lowercase hex of its sha256 (model.TreeSum), and
// nil where it is. It reads the files Fill would copy, names the first that
// differs, and places nothing. held is the walk of a copy the caller has held
// to the release's fingerprint: a list from anywhere else judges nothing. A run
// that is stopped reads no further file, and answers why it was stopped.
func PackageDiffers(ctx context.Context, tree port.Tree, pkg model.Root, held map[string]string) error {
	files, err := packageFiles(tree, pkg)
	if err != nil {
		return err
	}
	found := make(map[string]bool, len(files))
	for _, at := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		found[at] = true
		want, ok := held[at]
		if !ok {
			return otherFiles(refuse(FileChanged, "the installed package holds %s, which the release does not", cut(at)))
		}
		data, err := packageFile(tree, pkg, at)
		if err != nil {
			return err
		}
		if digest.Hex(data) != want {
			return otherFiles(refuse(FileChanged, "the installed package's %s is not the release's file", cut(at)))
		}
	}
	var gone []string
	for at := range held {
		if !found[at] {
			gone = append(gone, at)
		}
	}
	if len(gone) > 0 {
		return otherFiles(refuse(FileMissing, "the installed package has no %s, which the release holds", cut(slices.Min(gone))))
	}
	return nil
}

// otherFiles is the refusal err as one that also matches port.ErrOtherFiles: the
// package was read, and its files are not the release's.
func otherFiles(err error) error { return fmt.Errorf("%w: %w", port.ErrOtherFiles, err) }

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
