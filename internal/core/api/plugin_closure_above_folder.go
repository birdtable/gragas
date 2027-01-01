package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// folder is why the folders on p's way keep it from being given, "" where none
// does.
func (a aboveConfig) folder(p string) string {
	// .gragas holds what only a lock judges, and another project's lock is not
	// read here
	if project.OfGragasOrGit(p) {
		return "it is in a folder of gragas or of git, from which the built files in this project's lock alone are given"
	}
	// the folder is a link into the project in the scratch folder, not a copy
	if a.installed(p) {
		return "it is in " + a.resolveFrom + ", the folder of installed packages, whose files are not copied: name the package"
	}
	return ""
}

// installed is whether a step of p is the manifest's folder of installed
// packages.
func (a aboveConfig) installed(p string) bool {
	if a.resolveFrom == "" {
		return false
	}
	steps, n := strings.Split(p, "/"), strings.Count(a.resolveFrom, "/")+1
	for i := 0; i+n <= len(steps); i++ {
		if sameNames(strings.Join(steps[i:i+n], "/"), a.resolveFrom) {
			return true
		}
	}
	return false
}

// sameNames is whether a and b are one path on a disk that folds case.
func sameNames(a, b string) bool {
	x, y := strings.Split(a, "/"), strings.Split(b, "/")
	return slices.EqualFunc(x, y, model.SameName)
}

// copyAbove writes into the scratch folder at to the file at p that a step
// names and that is no file of the config's own folder to mirror, where it is
// given.
func (c closing) copyAbove(ctx context.Context, p, to string, entries []model.Entry) error {
	data, ok, err := c.admit(ctx, p, entries)
	if err != nil || !ok {
		return err
	}
	var into model.Root
	if err := c.put(&into, to, data); err != nil {
		return fmt.Errorf("the file %s could not be mirrored: %w", p, err)
	}
	return nil
}

// kind is why the project's own file at p is not given to a config outside its
// folder, "" where it is.
func (a aboveConfig) kind(p string) string {
	if why := a.folder(p); why != "" {
		return why
	}
	ext := strings.ToLower(path.Ext(p))
	if ext == "" || !slices.Contains(a.exts, ext) {
		return "its extension is none of the tool's config names"
	}
	return a.level(p)
}
