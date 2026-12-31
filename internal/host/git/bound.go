package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/watch"
)

// fetchBytes is the most a fetch from a source may write: the most a release
// may hold (releaseBytes) and 64 MiB beside it, for its commit, its trees and
// what a pack adds, so no release the size cap lets through is refused.
const fetchBytes = releaseBytes + 64<<20

// lookEvery is how long a fetch runs between two looks at what it has written.
const lookEvery = 250 * time.Millisecond

// fetchFrom runs f into own, a bare repository of the run's work folder, held
// to fetchBytes: the one place a release's fetch, a tag's message and a
// branch's tip are received. What the fetch writes is measured while git
// runs, and once more after it has ended, before anything reads it. Past the
// bound, or where it cannot be measured, git is ended and the answer is a
// *Refused, whatever git answered: it is no source that could not be reached
// and no fetch that was late.
func (g *Git) fetchFrom(ctx context.Context, own string, w work, f remoteFetch) error {
	ended, err := watch.While(ctx, g.look,
		func(ctx context.Context) error { return g.fetchInto(ctx, own, w, f.v, f.src, f.vals) },
		func() error { return g.withinBound(own, f) })
	// %w alone: each says what it has to, and wrapping adds no words
	if ended != nil {
		return fmt.Errorf("%w", ended)
	}
	if err != nil {
		return fmt.Errorf("%w", err)
	}
	return nil
}

// withinBound is nil while what the fetch f has written into own is within the
// bound, and else its refusal.
func (g *Git) withinBound(own string, f remoteFetch) error {
	what := "git fetch of " + fetched(f.v, f.vals)
	n, err := g.measure(filepath.Join(own, "objects", "pack"))
	switch {
	case err != nil:
		return fetchRefused(what+" was ended, as what it wrote could not be measured: "+err.Error(),
			"make the releases cache and the temp folder readable to this account")
	case n > g.bound:
		return fetchRefused(what+" wrote more than "+strconv.FormatInt(g.bound>>20, 10)+" MiB, the most a fetch may write",
			"use a source whose releases and default branch hold no more than "+strconv.Itoa(releaseBytes>>20)+" MiB of files")
	}
	return nil
}

// packBytes is how many bytes the files of dir hold, a folder git keeps its
// packs in, which holds no folder. A file that goes away between the listing
// and the look counts nothing.
//
// Each size is read from the file itself, through a Root, never taken from the
// listing. The handle Lstat opens on a file shares delete, so git can rename
// the file meanwhile.
func packBytes(dir string) (n int64, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, fmt.Errorf("open the packs: %w", err)
	}
	defer func() {
		if closed := root.Close(); closed != nil && err == nil {
			err = fmt.Errorf("close the packs: %w", closed)
		}
	}()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return 0, fmt.Errorf("list the packs: %w", err)
	}
	for _, e := range entries {
		info, err := root.Lstat(e.Name())
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return 0, fmt.Errorf("look at a pack: %w", err)
		default:
			n += info.Size()
		}
	}
	return n, nil
}

// fetchRefused is the *Refused of a fetch that was ended for what it wrote.
func fetchRefused(observed, fix string) error {
	r, err := model.NewRefusal(model.Refused, observed+", so nothing is fetched", nil, fix)
	if err != nil {
		return fmt.Errorf("make the fetch refusal: %w", err)
	}
	return &Refused{r}
}
