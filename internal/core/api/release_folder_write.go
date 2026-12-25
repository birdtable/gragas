package coreapi

// The write of a release folder: once, under the lock of the folder it is
// written in, and held to the fingerprint planned.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// writeFolder writes files to <out>/<version>/ and answers the treesum of
// the folder written, which must be want. out must exist; a version folder
// that exists already is refused, for a release folder is written once and
// never over another. The lock of out is held while the folder is written.
func writeFolder(ctx context.Context, p port.Ports, out, version string, files []model.File, want string) error {
	root, err := ReleasesFolder(p, out)
	if err != nil {
		return err
	}
	typed := out
	out, p = shownFolder(typed), typedPorts(p, typed)
	hold, err := waitForRoot(LockWait, nil)(ctx, p.Lock, root)
	if err != nil {
		return fmt.Errorf("the folder %s is busy (%w): %w", out, ErrFolderBusy, err)
	}
	werr := writeLocked(p, root, out, version, files)
	if rerr := p.Lock.Release(hold); rerr != nil && werr == nil {
		werr = fmt.Errorf("the lock on %s could not be put back: %w", out, rerr)
	}
	if werr != nil {
		return werr
	}
	written, err := p.Tree.OpenIn(root, version)
	if err != nil {
		return fmt.Errorf("open the release folder written: %w", err)
	}
	got, err := p.Remote.Sum(ctx, written)
	if err != nil {
		return fmt.Errorf("sum the release folder written: %w", folderCause(typed, err))
	}
	if got != want {
		return fmt.Errorf("the release folder %s written in %s sums to %s, not the %s planned", version, out, got, want)
	}
	return nil
}

// ReleasesFolder opens out, the folder releases are written in; one that is
// not there is refused, by a plan of a release as by its write.
func ReleasesFolder(p port.Ports, out string) (model.Root, error) {
	root, name, err := typedFolder(p.Tree, out)
	if errors.Is(err, fs.ErrNotExist) {
		return "", &release.Refusal{Msg: fmt.Sprintf("the folder %s does not exist", name), Hint: "make the folder the releases are written in, then run this again", Advice: true}
	}
	if err != nil {
		return "", fmt.Errorf("open %s: %w", name, err)
	}
	return root, nil
}

// writeLocked is writeFolder's writes, under the lock of root, which a refusal
// calls out.
func writeLocked(p port.Ports, root model.Root, out, version string, files []model.File) error {
	if _, err := p.Tree.Stat(root, version); err == nil {
		return &release.Refusal{
			Msg:  fmt.Sprintf("the release %s is written already in %s", version, out),
			Hint: "a release folder is written once; make the next release, or write this one to another folder", Advice: true,
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("look for %s in %s: %w", version, out, err)
	}
	for _, f := range files {
		if err := p.Writer.Replace(root, path.Join(version, f.Path), f.Data); err != nil {
			return fmt.Errorf("%s could not be written: %w", f.Path, err)
		}
	}
	return nil
}
