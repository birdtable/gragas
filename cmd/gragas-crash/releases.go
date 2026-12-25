package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/host/treepin"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldReleases is the Medium port of a run given -releases: every source is
// that folder, <version>/ for each release and <version>.tag beside it with
// the message of the release's tag, each on the one commit. No git is started,
// so a pin can name one fixed URL and each root of the crash journey ends in
// the same bytes. A release is copied into cache, the releases cache of the
// run's account, the one place gragas reads one from.
type heldReleases struct{ dir, cache string }

var _ port.Medium = heldReleases{}

// summing is the Remote port beside it: a copy's fingerprint, and no git.
type summing struct{ root.NoRemote }

func (s summing) Sum(ctx context.Context, dir model.Root) (string, error) {
	sum, err := s.SumFiles(ctx, dir)
	return sum.Fingerprint, err
}

func (summing) SumFiles(_ context.Context, dir model.Root) (model.TreeSum, error) {
	sum, listing, err := treepin.Listed(filepath.FromSlash(string(dir)), 100, 1<<20)
	if err != nil {
		return model.TreeSum{}, fmt.Errorf("sum the release: %w", err)
	}
	return model.TreeSumOf(dir, sum, listing), nil
}

// sources is the makers of the run's Remote and Medium: no git in either, and
// dir's releases in the Medium when -releases gave it.
func sources(dir, cache string) (func(string) (port.Remote, error), func(string) (port.Medium, error)) {
	if dir == "" {
		return root.NoGitRemote, root.NoGitMedium
	}
	return func(string) (port.Remote, error) { return summing{}, nil }, func(string) (port.Medium, error) {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, fmt.Errorf("-releases %s: %w", dir, err)
		}
		return heldReleases{dir: abs, cache: cache}, nil
	}
}

func (h heldReleases) Versions(context.Context, string) ([]string, []string, error) {
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		return nil, nil, fmt.Errorf("list the releases: %w", err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out, nil, nil
}

func (h heldReleases) Release(ctx context.Context, from, version string) (model.Placed, error) {
	held, err := h.Held(ctx, from, version)
	if !errors.Is(err, port.ErrNotFetched) {
		return held, err
	}
	if err := os.CopyFS(filepath.Join(h.cache, version), os.DirFS(filepath.Join(h.dir, version))); err != nil {
		return model.Placed{}, fmt.Errorf("copy release %s: %w", version, err)
	}
	return h.Held(ctx, from, version)
}

func (h heldReleases) Held(_ context.Context, _, version string) (model.Placed, error) {
	folder := filepath.Join(h.cache, version)
	if _, err := os.Stat(folder); err != nil {
		return model.Placed{}, fmt.Errorf("%w: release %s: %w", port.ErrNotFetched, version, err)
	}
	message, err := fs.ReadFile(os.DirFS(h.dir), version+".tag")
	if err != nil {
		return model.Placed{}, fmt.Errorf("read the tag of release %s: %w", version, err)
	}
	return model.Placed{Root: model.Root(filepath.ToSlash(folder)),
		Info: model.TagInfo{Commit: theCommit, Message: string(message), Annotated: true}}, nil
}

// Filled holds no copy: the crash journey's project has no installed package.
func (heldReleases) Filled(_ context.Context, hash string) (model.Root, error) {
	return "", fmt.Errorf("%w: no copy of %s was filled", port.ErrNotFetched, hash)
}

func (heldReleases) Fill(context.Context, string, func(put func(path string, data []byte) error) error) (model.Root, error) {
	return "", fmt.Errorf("fill a release from an installed package: %w", port.ErrUnavailable)
}

func (heldReleases) Withdrawn(context.Context, string) (model.TipFile, error) {
	return model.TipFile{Bytes: []byte("format: 1\nwithdrawn: []\n"), Commit: theCommit}, nil
}
