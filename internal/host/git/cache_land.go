package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-gitrun/gitrun"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// A fetch with no history writes its repository's shallow file, and holds
// shallow.lock there for as long as it receives. The cache's repository of a
// source is shared by every run, so a fetch receives into a repository of the
// run's own work folder, and only the short step that brings it into the
// cache's repository writes there, under one lock of that repository.

// cacheRepository is the cache's bare repository of one source: cache, the
// releases cache held open, name, the source's name in it, and repo, the
// repository's path.
type cacheRepository struct {
	cache *os.Root
	name  string
	repo  string
}

// locked runs write under the lock of r, which every writer of r takes. It
// waits no longer than a fetch may take for another run to let go of it.
// Under it a shallow.lock in r is nobody's, left by a run that was killed,
// and is taken away.
func (g *Git) locked(ctx context.Context, r cacheRepository, write func() error) (err error) {
	bounded, cancel := context.WithTimeout(ctx, g.lockWait)
	defer cancel()
	held, err := lock.WaitIn(bounded, r.cache, r.name+".lock", "")
	switch {
	case err != nil && ctx.Err() != nil:
		return fmt.Errorf("the wait for the releases cache was ended: %w", ctx.Err())
	case lock.IsHeld(err):
		return g.failed("the releases cache is held by another run", err)
	case err != nil:
		return g.failed("the lock of the releases cache could not be taken", err)
	}
	defer func() { err = errors.Join(err, held.Release()) }()
	if err := r.cache.Remove(r.name + ".git/shallow.lock"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return g.failed("a lock left in the releases cache could not be removed", err)
	}
	return write()
}

// remoteFetch is a fetch from a source: its verb, the source and the verb's
// values.
type remoteFetch struct {
	v    verb
	src  value
	vals []value
}

// landing is the fetch that brings what was received into the cache's
// repository: its verb, and the refs that follow the source.
type landing struct {
	v    verb
	refs []value
}

// received runs f into a bare repository of w's own, and then
// brings what it received into r by land, a fetch from that folder,
// under r's lock.
func (g *Git) received(ctx context.Context, r cacheRepository, w work, f remoteFetch, land landing) (rerr error) {
	// What is received lies in the account's temp folder, where a later run
	// takes away what a killed run left (hosttrust.FreshFolder).
	in, err := newWork(g.cfg.Mounts, "", cacheAndSource(g.cfg.Releases, f.src)...)
	if refused := tempRefused(err); refused != nil {
		return &notAsked{refused}
	}
	if err != nil {
		return g.failed("the folder the fetch is received in could not be made", err)
	}
	defer g.done(in, &rerr)
	own, err := g.ownRepo(ctx, in, "recv.git")
	if err != nil {
		return err
	}
	if err := g.fetchFrom(ctx, own, w, f); err != nil {
		return err
	}
	from, err := parsePath(g.cfg.Say, own)
	if err != nil {
		return fmt.Errorf("the folder the fetch was received in: %w", err)
	}
	err = g.locked(ctx, r, func() error {
		if err := g.cache(ctx, r.repo, w); err != nil {
			return err
		}
		return g.fetchInto(ctx, r.repo, w, land.v, from, append([]value{from}, land.refs...))
	})
	if err != nil {
		return &notLanded{err}
	}
	return nil
}

// cacheAndSource is what the work folder of a read of src is kept apart from:
// the releases cache, "" for none, and src where it is a folder.
func cacheAndSource(releases string, src value) []hosttrust.Apart {
	apart := []hosttrust.Apart{{Name: "the releases cache", Dir: releases}}
	if src.kind == kindPath {
		apart = append(apart, hosttrust.Apart{Name: "the source folder", Dir: src.text})
	}
	return apart
}

// notAsked is the refusal of the temp folder a fetch was to be received in, so
// the source was never asked.
type notAsked struct{ error }

func (e *notAsked) Unwrap() error { return e.error }

// notLanded is the failure of a fetch that was received and that the cache
// did not take in.
type notLanded struct{ error }

func (n *notLanded) Unwrap() error { return n.error }

// ownRepo makes the bare repository named name in the work folder of w.
func (g *Git) ownRepo(ctx context.Context, w work, name string) (string, error) {
	root, err := os.OpenRoot(w.dir)
	if err != nil {
		return "", g.failed("the folder the fetch is received in could not be opened", err)
	}
	if err := errors.Join(private(root, name), root.Close()); err != nil {
		return "", g.failed("the folder the fetch is received in could not be made", err)
	}
	repo := filepath.Join(w.dir, name)
	if err := g.cache(ctx, repo, w); err != nil {
		return "", err
	}
	return repo, nil
}

// landTag is the fetch that brings the received tag t into the cache's
// repository.
func landTag(t value) landing {
	v := verbFetch()
	v.v.Name = "land-tag"
	return landing{v: v, refs: []value{t}}
}

// landTip is the fetch that brings a received tip into the cache's
// repository: tipRef to tipRef.
func landTip() landing {
	v := tipOf(verbFetch())
	v.v.Args = slices.Clone(v.v.Args)
	v.v.Name = "land-tip"
	v.v.Args[len(v.v.Args)-1] = gitrun.Word("+" + tipRef + ":" + tipRef)
	return landing{v: v}
}
