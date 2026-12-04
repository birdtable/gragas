package coreapi

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/readglob"
)

// unit is a folder of the project that has a scope of its own: the pin's
// folder, and each folder that holds a package's manifest.
type unit struct {
	dir   string
	scope project.Scope
}

// projectUnits are the project's units, the pin's folder first, then the
// packages in path order, each with its scope (project.ScopeOf). With no
// manifest name there is one unit, of the pin's parts and kinds. A manifest
// that cannot be read, is refused or widens the pin is the error ScopeOf
// answers, which the caller reads as not ready, as it reads a pin it refuses.
// The packages are found among the files git tracks; with no git, or a
// history that will not open or read, by a walk of the work tree, which skips
// .git. The count is the packages that walk found, 0 when git's index was
// read: the caller says so in a row (walkedRow), since a walk counts a
// manifest git does not track. A walk that finds none found what the index
// would have, so it is 0 too.
func projectUnits(ctx context.Context, tree port.Tree, repo fs.FS, l project.Loaded, ask ProjectAsk) ([]unit, int, error) {
	names := project.Names(ask.Files)
	if names.Manifest == "" {
		return []unit{{dir: l.Folder, scope: project.Scope{Parts: slices.Clone(l.Pin.Parts), Kinds: slices.Clone(l.Pin.Kinds)}}}, 0, nil
	}
	dirs, walked, err := manifestDirs(ctx, repo, l, names.Manifest, ask.OpenHistory)
	if err != nil {
		return nil, 0, err
	}
	out := make([]unit, 0, len(dirs)+1)
	for _, dir := range append([]string{l.Folder}, dirs...) {
		s, err := project.ScopeOf(tree, l, names, dir)
		if err != nil {
			return nil, 0, fmt.Errorf("the scope of a folder could not be read: %w", err)
		}
		if len(s.Widened) > 0 {
			return nil, 0, &project.FileError{Finding: s.Widened[0]}
		}
		out = append(out, unit{dir: dir, scope: s})
	}
	if !walked {
		return out, 0, nil
	}
	return out, len(dirs), nil
}

// manifestDirs are the folders below the pin's folder, in path order, that
// hold a manifest named manifest: from the index when the history opens and
// reads, else from a walk of the work tree, and whether they came from the
// walk.
func manifestDirs(ctx context.Context, repo fs.FS, l project.Loaded, manifest string, open func() (port.History, error)) ([]string, bool, error) {
	var paths []string
	tracked, ok := trackedPaths(ctx, l.Root, open)
	if ok {
		paths = tracked
	} else {
		start := l.Folder
		if start == "" {
			start = "."
		}
		err := fs.WalkDir(repo, start, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && d.Name() == ".git":
				return fs.SkipDir
			case !d.IsDir():
				paths = append(paths, p)
			}
			return nil
		})
		if err != nil {
			return nil, false, fmt.Errorf("look for the packages' manifests: %w", err)
		}
	}
	var out []string
	for _, p := range paths {
		dir, ok := strings.CutSuffix(p, "/"+manifest)
		if !ok || dir == l.Folder || l.Folder != "" && !strings.HasPrefix(dir, l.Folder+"/") {
			continue
		}
		out = append(out, dir)
	}
	slices.Sort(out)
	return slices.Compact(out), !ok, nil
}

// unitRows are the not-checked rows of the units: the kinds row when the pin
// declares no kinds and a rule in scope is scoped or exempted by kind, then
// the walk's row when the packages were found by a walk of the work tree.
// Each names what the check could not narrow or vouch for, so neither passes
// in silence.
func unitRows(sc scoped, pinPath string, walked int) []model.NotChecked {
	var out []model.NotChecked
	if sc.unnarrowed > 0 {
		out = append(out, model.NotChecked{Msg: fmt.Sprintf("kinds: %s declares no kinds, so %d rule(s) scoped or exempted by kind were not narrowed by kind", pinPath, sc.unnarrowed)})
	}
	if walked > 0 {
		out = append(out, model.NotChecked{Msg: walkedRow(walked)})
	}
	return out
}

// walkedRow says that n packages were found by a walk of the work tree, not
// from git's index, as check says of a history it cannot open: with no reason,
// which would name the host.
func walkedRow(n int) string {
	return fmt.Sprintf("packages: git's index could not be read, so %d package(s) were found by a walk of the work tree, which counts a manifest git does not track", n)
}

// globsUnread is the first rule of the parts named, active or on trial, whose
// scope or exemption gives a path readglob does not read, and readglob's
// refusal, which names the glob; "" and nil when every path reads. Such a glob would match no folder: in a
// scope that drops the rule in silence, and in an exemption it lifts nothing.
func globsUnread(b model.Book, parts []string) (string, error) {
	for _, r := range b.Rules {
		part, _, _ := strings.Cut(string(r.ID), ".")
		if r.Status != model.Active && r.Status != model.Trial || !slices.Contains(parts, part) {
			continue
		}
		var paths []string
		if r.Scope != nil {
			paths = append(paths, r.Scope.Paths...)
		}
		for _, e := range r.Exemptions {
			paths = append(paths, e.Paths...)
		}
		for _, g := range paths {
			if _, err := readglob.Parts(g); err != nil {
				return string(r.ID), err
			}
		}
	}
	return "", nil
}

// trackedPaths are the paths of the files git's index holds, and whether the
// history could be opened and read.
func trackedPaths(ctx context.Context, root model.Root, open func() (port.History, error)) ([]string, bool) {
	if open == nil {
		return nil, false
	}
	h, err := open()
	if err != nil {
		return nil, false
	}
	entries, err := h.Files(ctx, root, "")
	if err != nil {
		return nil, false
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.Dir {
			out = append(out, e.Path)
		}
	}
	return out, true
}

// folderGlob is project.Glob over readglob's grammar: dir, split at its
// slashes, matches the glob. A glob outside the grammar matches nothing, but
// none reaches it: bookReady refuses the book first (globsUnread).
func folderGlob(glob, dir string) bool {
	g, err := readglob.Parts(glob)
	if err != nil {
		return false
	}
	var parts []string
	if dir != "" {
		parts = strings.Split(dir, "/")
	}
	return readglob.Match(g, parts)
}
