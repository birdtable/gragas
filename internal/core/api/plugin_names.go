package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
)

// names answers a read of names alone: each tracked file of the config's
// folder that glob matches is placed as an empty file at its path, and res
// lists those paths. No content of the project is read. Links and special files
// are left out, as the mirror leaves them out, and so is a tracked file that is
// gone from disk. A file the scratch folder holds already, one of the config
// set or of an earlier read, stays as it is. Past plugin.MaxNames paths, res
// says how many were left out and in how many folders.
func (c closing) names(ctx context.Context, glob string, res plugin.Result) (plugin.Result, error) {
	res.Files, res.Paths, res.LeftOut = []plugin.File{}, []string{}, nil
	g, err := pathglob.Parse(glob)
	if err != nil {
		return res, nil
	}
	entries, err := c.tracked(ctx)
	if err != nil {
		return plugin.Result{}, err
	}
	found, err := c.named(ctx, glob, g, entries)
	if err != nil {
		return plugin.Result{}, err
	}
	if len(found) > plugin.MaxNames {
		folders := map[string]bool{}
		for _, rel := range found[plugin.MaxNames:] {
			folders[path.Dir(rel)] = true
		}
		res.LeftOut = &plugin.LeftOut{Paths: len(found) - plugin.MaxNames, Folders: len(folders)}
		found = found[:plugin.MaxNames]
	}
	if err := c.placeEmpty(found); err != nil {
		return plugin.Result{}, err
	}
	res.Paths = found
	return res, nil
}

// named is the paths a read of names answers for glob: the one file it names
// outside the config's folder where that is given, else those of the folder.
func (c closing) named(ctx context.Context, glob string, g pathglob.Glob, entries []model.Entry) ([]string, error) {
	if p, ok := c.outside(glob); ok {
		_, given, err := c.admit(ctx, p, entries)
		if err != nil || !given {
			return []string{}, err
		}
		return []string{p}, nil
	}
	if err := c.submodules(g, entries); err != nil {
		return nil, err
	}
	return c.there(g, entries)
}

// there is the paths below the config's folder, in order, of the entries that g
// matches and that are a plain file on disk.
func (c closing) there(g pathglob.Glob, entries []model.Entry) ([]string, error) {
	found := []string{}
	for _, e := range entries {
		if e.Dir || e.Link || e.Special || e.Submodule {
			continue
		}
		rel, below := c.inMatch(e.Path)
		if !below || !g.Match(rel) {
			continue
		}
		at, err := c.tree.Stat(c.root, e.Path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // tracked and deleted
		}
		if err != nil {
			return nil, fmt.Errorf("the file %s could not be looked at: %w", e.Path, err)
		}
		if at.Dir || at.Link || at.Special {
			continue
		}
		found = append(found, rel)
	}
	slices.Sort(found)
	return found, nil
}

// placeEmpty writes an empty file in the scratch folder at each of paths where
// there is none.
func (c closing) placeEmpty(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	into, err := c.tree.Open(string(c.scratch))
	if err != nil {
		return fmt.Errorf("the scratch folder could not be opened: %w", err)
	}
	for _, rel := range paths {
		_, err := c.tree.Stat(into, rel)
		if err == nil {
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the scratch folder's %s could not be looked at: %w", rel, err)
		}
		if err := c.writer.Replace(into, rel, nil); err != nil {
			return fmt.Errorf("the name %s could not be placed: %w", rel, err)
		}
	}
	return nil
}
