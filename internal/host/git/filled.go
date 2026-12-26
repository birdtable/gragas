package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A filled copy is a release whose files the caller handed over, as a
// project's installed package holds them, and not one a source was asked for.
// It lies in a folder of the releases cache that no source has, below the hash
// of its own files, so it is found by that hash alone: a source, a version or
// a commit never leads to it, and what one project hands over is met only by a
// pin of the very same files.

// filledFolder is the folder of the releases cache that holds each filled
// copy. A source's folder is 32 hex digits, so it is never this one.
const filledFolder = "filled"

// treeHash opens a release's fingerprint, before its 64 lowercase hex digits.
const treeHash = "t2:"

// fillAt is the folder of the filled copy whose files have hash, and the
// releases cache's own folder. A hash in any other form names no folder.
func (g *Git) fillAt(hash string) (folder, rels string, err error) {
	if g.cfg.Releases == "" {
		return "", "", errors.New("the adapter was made with no releases cache, so no copy can be held in one")
	}
	r, err := parsePath(g.cfg.Say, g.cfg.Releases)
	if err != nil {
		return "", "", fmt.Errorf("the releases cache: %w", err)
	}
	sum, ok := strings.CutPrefix(hash, treeHash)
	if !ok || !placedFill(filledFolder, sum) {
		return "", "", fmt.Errorf("%q is no release's fingerprint, %q and 64 lowercase hex digits", clip(g.cfg.Say, []byte(hash)), treeHash)
	}
	return filepath.Join(r.text, filledFolder, sum), r.text, nil
}

// placedFill says whether the two parts of a path below the releases cache
// are a filled copy's: filledFolder, and 64 lowercase hex digits.
func placedFill(top, name string) bool {
	return top == filledFolder && len(name) == 64 && lowerHex(name)
}

// Filled answers the folder of the filled copy placed for hash, from the
// releases cache alone, and port.ErrNotFetched when there is none. It is not
// held to hash again here: the caller walks it, as it walks a fetched one.
func (g *Git) Filled(_ context.Context, hash string) (model.Root, error) {
	folder, _, err := g.fillAt(hash)
	if err != nil {
		return "", err
	}
	there, err := g.filled(folder)
	if err != nil {
		return "", err
	}
	if !there {
		return "", fmt.Errorf("%w: no copy of a release with the fingerprint %s was filled", port.ErrNotFetched, hash)
	}
	return model.Root(filepath.ToSlash(folder)), nil
}

// Fill places the files that files hands to put as the filled copy of hash,
// and answers its folder. They are written to a new private folder first, no
// more of them than a release may hold, and that folder is walked: only when
// its fingerprint is hash is it given its name, so nothing under a hash's name
// was put there unheld. An error of files, or another fingerprint, leaves
// nothing behind. A copy another run placed meanwhile is kept.
func (g *Git) Fill(ctx context.Context, hash string, files func(put func(path string, data []byte) error) error) (_ model.Root, err error) {
	folder, rels, err := g.fillAt(hash)
	if err != nil {
		return "", err
	}
	cache, err := g.openCache(rels)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, cache.Close()) }()
	if err := g.dropEmpty(cache, filledFolder, folder); err != nil {
		return "", err
	}
	err = g.unpack(cache, filledFolder, folder, func(made *os.Root, dir string) error {
		if err := files(g.fillFile(made)); err != nil {
			return err
		}
		sum, err := g.SumFiles(ctx, model.Root(filepath.ToSlash(dir)))
		if err != nil {
			return err
		}
		if sum.Fingerprint != hash {
			return &OtherFiles{Want: hash, Got: sum.Fingerprint}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return model.Root(filepath.ToSlash(folder)), nil
}

// OtherFiles is a copy that was to be filled and has another fingerprint than
// the one it was filled for, so it was not placed.
type OtherFiles struct {
	// Want is the fingerprint asked for.
	Want string
	// Got is the one the files have.
	Got string
}

func (e *OtherFiles) Error() string {
	return "the files have the fingerprint " + e.Got + ", and " + e.Want + " was asked for"
}

func (e *OtherFiles) Unwrap() error { return port.ErrOtherFiles }

// fillFile is the put that writes each file into made: a new file at a plain
// path inside it, owned and readable as gragas's own files are whatever its
// mode was, and no more files or bytes than a release may hold.
func (g *Git) fillFile(made *os.Root) func(path string, data []byte) error {
	count, size := 0, int64(0)
	return func(path string, data []byte) error {
		name, err := filepath.Localize(path)
		if err != nil || path == "." || !fs.ValidPath(path) {
			return fmt.Errorf("%q is not a clean name inside a release", clip(g.cfg.Say, []byte(path)))
		}
		if top, _, _ := strings.Cut(path, "/"); top == ".git" {
			return fmt.Errorf("%q is in a .git folder, which no fingerprint covers", clip(g.cfg.Say, []byte(path)))
		}
		count++
		size += int64(len(data))
		if count > releaseEntries || size > releaseBytes {
			return fmt.Errorf("there are more than the %d files or %d bytes a release may hold", releaseEntries, releaseBytes)
		}
		return g.writeEntry(made, name, false, bytes.NewReader(data), int64(len(data)))
	}
}
