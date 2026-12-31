package coreapi

// A config below the project's folder may take in a file outside its folder: a
// shared base, above it or in a folder beside it, or the file gragas built for
// its tool. Where the tool extends files and loads no code, the scratch folder
// of such a read has the project's shape, the run is at its top and the config
// lies at its own depth, so a step's glob is a path of the project.
//
// A wildcard gives the config's own folder and nothing else. Outside it, a step
// is served only where it names one file in full, and that file is either
//
//   - a file of the project, with the extension of one of the manifest's
//     config names, tracked, plain, reached through no link, in no folder of
//     gragas or of git and none of installed packages; or
//   - a built file of the tool in .gragas/presets, as the lock holds it.
//
// Where the named file stands and is not given, the read ends with the reason,
// before the plugin can call a tracked file untracked. Where nothing stands, or
// a folder does, nothing is given and the plugin's own words are true.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// aboveConfig is set for a read of a config whose scratch folder has the
// project's shape.
type aboveConfig struct {
	tool     string   // the tool, whose folder in .gragas/presets holds its built files
	exts     []string // the extensions of the manifest's config names, in lower case
	isolated bool     // the run is at the isolated level
	// resolveFrom is the manifest's folder of installed packages, "" where it
	// has none.
	resolveFrom string
	// locked is the digest the lock holds for each placed file, by its path.
	locked func() (map[string]string, error)
}

// shaped is whether a read of the config named name in dir has the project's
// shape: a tool that loads code is left as it was, since what it takes in by a
// relative path it would run.
func shaped(m plugin.Tool, name, dir string) bool {
	_, placed := project.PlacedIn(name)
	return dir != "" && !placed && m.Extends && !loadsCode(m)
}

// configIn is the config named name in dir as a read lays it out: its path in
// the scratch folder and as the plugin is told it, the folder of the scratch
// folder it lies under, the links of its dependencies, and aboveConfig where
// the scratch folder has the project's shape.
func (r pluginRead) configIn(m plugin.Tool, name, dir string, links depLinks, level model.Level) (at, under string, _ depLinks, above *aboveConfig) {
	if r.tree == nil || r.writer == nil || !shaped(m, name, dir) {
		return path.Base(name), links.under, links, nil
	}
	return path.Join(dir, path.Base(name)), "", links.fromTop(r.root), aboveFor(r.tree, r.root, m, level)
}

// aboveFor is the aboveConfig of a read of m's config at level.
func aboveFor(tree port.Tree, root model.Root, m plugin.Tool, level model.Level) *aboveConfig {
	var exts []string
	if m.Config != nil {
		for _, f := range m.Config.Files {
			// a name whose only dot is its first, .toolrc, has no extension
			if ext := path.Ext(f); ext != path.Base(f) {
				exts = append(exts, strings.ToLower(ext))
			}
		}
	}
	var resolveFrom string
	if m.ResolveFrom != nil {
		resolveFrom = *m.ResolveFrom
	}
	return &aboveConfig{tool: m.Tool, exts: exts, isolated: level == model.Isolated, resolveFrom: resolveFrom, locked: func() (map[string]string, error) {
		return lockedPlaces(tree, root)
	}}
}

// lockedPlaces is the digest the project's lock holds for each placed file,
// none where the project has no lock.
func lockedPlaces(tree port.Tree, root model.Root) (map[string]string, error) {
	data, err := tree.ReadWithin(root, project.LockPath, plugin.MaxFiles, port.AnyName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the lock could not be read: %w", err)
	}
	lock, err := project.ReadLockRecord(project.LockPath, data)
	if err != nil {
		return nil, lockRefused(tree, root, fmt.Errorf("the lock could not be read: %w", err))
	}
	out := map[string]string{}
	for _, f := range lock.Tools {
		out[f.Path] = f.Digest
	}
	return out, nil
}

// outside is the path glob names in full outside the config's folder, and
// whether it is one. It does not refuse "..": closing.Run has the host read the
// glob before this is asked, which does, and pathglob.Parse alone lets it
// through, so this hangs on that order.
func (c closing) outside(glob string) (string, bool) {
	if c.above == nil || strings.ContainsAny(glob, "*?") {
		return "", false
	}
	_, below := under(c.dir, glob)
	return glob, !below
}

// inMatch is the path of an entry as a glob of this read sees it, and whether
// the entry lies in the config's folder.
func (c closing) inMatch(p string) (string, bool) {
	rel, below := under(c.dir, p)
	if c.above != nil {
		return p, below
	}
	return rel, below
}

// admit is the bytes of the file at p outside the config's folder, and false
// where nothing stands there to give. A file that stands and is not given is an
// error that says why.
func (c closing) admit(ctx context.Context, p string, entries []model.Entry) ([]byte, bool, error) {
	stands, why, err := c.standing(p, entries)
	if err != nil || !stands && why == "" {
		return nil, false, err
	}
	if why == "" {
		why, err = c.above.allowed(p)
	}
	if why == "" && err == nil {
		why, err = c.repository(p, entries)
	}
	var data []byte
	if why == "" && err == nil {
		data, why, err = c.bytesOfAbove(p)
	}
	switch {
	case err != nil:
		return nil, false, err
	case why != "":
		return nil, false, c.notGiven(p, why)
	}
	return data, data != nil, nil
}

// standing is whether a tracked plain file may stand at p: false with no why
// where nothing is there or a folder is.
func (c closing) standing(p string, entries []model.Entry) (bool, string, error) {
	i := slices.IndexFunc(entries, func(e model.Entry) bool { return e.Path == p })
	if i < 0 {
		if j := slices.IndexFunc(entries, func(e model.Entry) bool { return sameNames(e.Path, p) }); j >= 0 {
			return false, "it differs by case alone from " + entries[j].Path, nil
		}
	}
	at, err := c.tree.Stat(c.root, p)
	missing := errors.Is(err, fs.ErrNotExist)
	switch {
	case errors.Is(err, port.ErrLinked), err == nil && at.Link, i >= 0 && entries[i].Link:
		return false, linkedWhy, nil
	case err != nil && !missing:
		return false, "", fmt.Errorf("the file %s could not be looked at: %w", p, err)
	case at.Dir, missing && i < 0:
		return false, "", nil
	case i < 0:
		why, err := c.whyUntracked(p, entries)
		return false, why, err
	case at.Special || entries[i].Special || entries[i].Submodule:
		return false, "it is no plain file", nil
	}
	// a tracked file the tree does not show is left to the read to judge
	return true, "", nil
}

// whyUntracked is what is said of a file that is there and git does not track.
// Where adding it to git would be no way out, it says why instead.
func (c closing) whyUntracked(p string, entries []model.Entry) (string, error) {
	// a config at the project's root has no above, and a built file of this
	// project is the project's to add
	if c.above != nil && project.PlacedTool(p) == "" {
		if why := c.above.folder(p); why != "" {
			return why, nil
		}
	}
	// the history lists a submodule as one entry and none of its files
	why, err := c.repository(p, entries)
	if why == "" {
		why = untrackedWhy
	}
	return why, err
}

const linkedWhy = "it is a link, or is reached through one"

// untrackedWhy is what is said of a file that is there and git does not
// track, whichever tool's read met it.
const untrackedWhy = "it is not tracked: add it to git, then check again"

// level is why p is not given at this read's level, "" where it is.
func (a aboveConfig) level(p string) string {
	if !a.isolated || dataConfig(p) {
		return ""
	}
	return "a read at the isolated level is given data files alone, and " + path.Ext(p) + " is none"
}

// allowed is why p is not a path this read gives from outside the config's
// folder, "" where it is one.
func (a aboveConfig) allowed(p string) (string, error) {
	switch built := project.PlacedTool(p); built {
	case "":
		return a.kind(p), nil
	case a.tool:
		return a.level(p), nil
	default:
		return "it is built for another tool, " + built, nil
	}
}

// repository is why p lies in a submodule or a repository of its own, "" where
// no folder on its way is one.
func (c closing) repository(p string, entries []model.Entry) (string, error) {
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		_, err := c.tree.Stat(c.root, path.Join(dir, ".git"))
		held := slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Submodule && e.Path == dir })
		if held || err == nil {
			return "the folder " + dir + " is a submodule or a repository of its own", nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("the folder %s could not be read: %w", dir, err)
		}
	}
	return "", nil
}

// bytesOfAbove is the bytes of the file at p, nil with no why where it is
// gone, and a built file is judged on the very bytes that are handed over.
func (c closing) bytesOfAbove(p string) ([]byte, string, error) {
	data, err := c.tree.ReadWithin(c.root, p, plugin.MaxFile, port.SoleName)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, "", nil
	case errors.Is(err, port.ErrLinked):
		return nil, linkedWhy, nil
	case err != nil:
		return nil, "it could not be read: " + err.Error(), nil
	case project.PlacedTool(p) == "":
		return data, "", nil
	}
	locked, err := c.above.locked()
	if err != nil {
		return nil, "", err
	}
	want, ok := locked[p]
	switch {
	case !ok:
		return nil, "it is not in the lock, so it is no file gragas built", nil
	case !project.AsPlaced(data, want):
		return nil, "it has changed since gragas placed it", nil
	}
	return data, "", nil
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

// copyAbove writes into the scratch folder, at its own path, the file p outside
// the config's folder that a step names, where it is given.
func (c closing) copyAbove(ctx context.Context, p string, entries []model.Entry) error {
	data, ok, err := c.admit(ctx, p, entries)
	if err != nil || !ok {
		return err
	}
	var into model.Root
	if err := c.put(&into, p, data); err != nil {
		return fmt.Errorf("the file %s could not be mirrored: %w", p, err)
	}
	return nil
}
