package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/birdtable/gragas/internal/port"
)

// A config's set is what the plugin's plan reads: the scratch
// folder holds the config alone, so before a read step runs, the tracked files
// of the config's own folder that the step's glob matches are mirrored into
// the scratch folder, at the path the glob sees them at. A file no glob matches
// is never copied, so a .env beside the config stays in the project. The mirror
// holds the caps a read is held to (plugin.MaxFile, plugin.MaxFiles) and
// refuses, matching port.ErrRefused, a match past them.
//
// The tracked files are the history's index, since the disk's tree cannot say
// which they are. The index lists a submodule and not its files, so a config's
// folder that is or lies in a submodule or a repository of its own, and a
// submodule below it that holds a match on disk, are errors: no file is left
// out without a word.

// closing is the runner of a read's steps that mirrors the files a read step
// asks for before the host's runner reads them. A runner with no tree or
// writer mirrors nothing and runs as the host's does.
type closing struct {
	port.StepRunner
	tree    port.Tree
	writer  port.Writer
	history func() (port.History, error)
	root    model.Root // the project
	dir     string     // the config's folder in the project, "" for its root
	scratch model.Root // the scratch folder
	// whole says the tool reads every file the glob names, so one that cannot
	// be mirrored refuses the read and is not passed over.
	whole bool
	// beside is set for a placed config's read: the tool runs in the project
	// and finds files of its own there.
	beside *besidePlaced
	// above is set where the scratch folder has the project's shape.
	above *aboveConfig
	// own is set where the manifest does not say config.project: the read is
	// held to its own files.
	own *configOnly
	// untracked is given the first file a step named in full that git does not
	// track.
	untracked *error
}

func (c closing) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	// before anything is read, listed or copied
	if err := c.heldToOwn(s.Read); err != nil {
		return plugin.Result{}, err
	}
	if s.Read != nil && c.tree != nil && c.writer != nil {
		// The runner reads first: its read is refused when the folder is not
		// the bound one.
		res, err := c.StepRunner.Run(ctx, round, step, s)
		if err != nil {
			return res, err
		}
		if s.Read.Names != nil && *s.Read.Names {
			return c.names(ctx, s.Read.Glob, res)
		}
		if err := c.mirror(ctx, s.Read.Glob); err != nil {
			return plugin.Result{}, err
		}
	}
	return c.StepRunner.Run(ctx, round, step, s)
}

// mirror copies the tracked files of the config's folder that glob matches into
// the scratch folder. A glob outside the grammar mirrors nothing: the host's
// read step refuses it.
func (c closing) mirror(ctx context.Context, glob string) error {
	g, err := pathglob.Parse(glob)
	if err != nil {
		return nil
	}
	entries, err := c.tracked(ctx)
	if err != nil {
		return err
	}
	if named, ok := c.outside(glob); ok {
		return c.copyAbove(ctx, named, named, entries)
	}
	if c.own != nil {
		if at, ok := c.ownBuilt(glob); ok {
			// judged by the lock, as a built file above the config is
			c.above = c.own.judge
			return c.copyAbove(ctx, at, glob, entries)
		}
	}
	c.lookUntracked(glob, entries)
	if err := c.submodules(g, entries); err != nil {
		return err
	}
	if err := c.copyMatches(glob, g, entries); err != nil {
		return err
	}
	return c.copyNamed(glob, g, entries)
}

// copyMatches writes into the scratch folder each of entries that lies below
// the config's folder and matches g.
func (c closing) copyMatches(glob string, g pathglob.Glob, entries []model.Entry) error {
	total := 0
	var into model.Root // the scratch folder, opened for the first match
	for _, e := range entries {
		rel, below := c.inMatch(e.Path)
		if !below {
			continue
		}
		if err := c.passable(glob, g, e, rel); err != nil {
			return err
		}
		if e.Dir || e.Link || e.Special || e.Submodule || !g.Match(rel) {
			continue
		}
		if e.Size > plugin.MaxFile {
			return fmt.Errorf("the file %s the read matches holds %d bytes, more than the %d a file is given: %w", e.Path, e.Size, plugin.MaxFile, port.ErrRefused)
		}
		data, err := c.tree.ReadWithin(c.root, e.Path, plugin.MaxFile, port.SoleName)
		if errors.Is(err, fs.ErrNotExist) {
			continue // tracked and deleted: the tool would not find it either
		}
		if err != nil {
			return fmt.Errorf("the file %s could not be read to mirror: %w", e.Path, err)
		}
		// the bytes read, not the index's size, which an edit leaves behind
		total += len(data)
		if total > plugin.MaxFiles {
			return fmt.Errorf("the files the read matches hold more than the %d bytes a read gives: %w", plugin.MaxFiles, port.ErrRefused)
		}
		if err := c.put(&into, rel, data); err != nil {
			return fmt.Errorf("the file %s could not be mirrored: %w", e.Path, err)
		}
	}
	return nil
}

// put writes data at rel in the scratch folder, opening it into into for the
// first file: the writer writes under a root its tree opened, which the
// sandbox's folder is not yet.
func (c closing) put(into *model.Root, rel string, data []byte) error {
	if *into == "" {
		opened, err := c.tree.Open(string(c.scratch))
		if err != nil {
			return fmt.Errorf("the scratch folder could not be opened: %w", err)
		}
		*into = opened
	}
	return c.writer.Replace(*into, rel, data)
}

// under is p relative to the folder dir, "" for the root, and whether p lies
// below it.
func under(dir, p string) (string, bool) {
	if dir == "" {
		return p, p != ""
	}
	return strings.CutPrefix(p, dir+"/")
}

// tracked is the files the project's index holds, once no folder from the
// config's up to the project's is a repository of its own, whose files the
// project's index does not hold.
func (c closing) tracked(ctx context.Context) ([]model.Entry, error) {
	for dir := c.dir; dir != "" && dir != "."; dir = path.Dir(dir) {
		_, err := c.tree.Stat(c.root, path.Join(dir, ".git"))
		if err == nil {
			return nil, fmt.Errorf("the folder %s is a submodule or a repository of its own, whose files the project's history does not list: %w", dir, port.ErrRefused)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("the folder %s could not be read: %w", dir, err)
		}
	}
	if c.history == nil {
		return nil, fmt.Errorf("there is no history to list the tracked files: %w", port.ErrRefused)
	}
	h, err := c.history()
	if err != nil {
		return nil, fmt.Errorf("the tracked files could not be listed: %w", err)
	}
	entries, err := h.Files(ctx, c.root, "")
	if err != nil {
		return nil, fmt.Errorf("the tracked files could not be listed, which needs the project to be in a git repository: %w", err)
	}
	return entries, nil
}

// submodules refuses a submodule the index marks that the config's folder is
// or lies in, and one below that folder that holds a file on disk glob
// matches: the index lists none of its files.
func (c closing) submodules(glob pathglob.Glob, entries []model.Entry) error {
	for _, s := range entries {
		if !s.Submodule {
			continue
		}
		if c.dir == s.Path || strings.HasPrefix(c.dir, s.Path+"/") {
			return fmt.Errorf("the folder %s is a submodule, whose files the project's history does not list: %w", s.Path, port.ErrRefused)
		}
		if _, below := under(c.dir, s.Path); !below {
			continue
		}
		files, err := c.tree.List(c.root, s.Path, model.Every)
		if errors.Is(err, fs.ErrNotExist) {
			continue // not checked out: the tool would find nothing there
		}
		if err != nil {
			return fmt.Errorf("the submodule %s could not be listed: %w", s.Path, err)
		}
		for _, f := range files {
			if rel, _ := c.inMatch(f.Path); !f.Dir && glob.Match(rel) {
				return fmt.Errorf("the file %s the read matches is in the submodule %s, whose files the project's history does not list: %w", f.Path, s.Path, port.ErrRefused)
			}
		}
	}
	return nil
}

// passable refuses the entry at rel where a read of every file the glob names
// cannot pass it over: a link or a special file the glob may reach, and a name
// that is the glob's folder in another case, which a disk that folds case gives
// the tool.
func (c closing) passable(glob string, g pathglob.Glob, e model.Entry, rel string) error {
	if !c.whole || rel == "" {
		return nil
	}
	start := startOf(glob)
	if (e.Link || e.Special) && onTheWay(start, g, rel) {
		return fmt.Errorf("%s is a link or no plain file, where the tool reads rules, and it is not followed: %w", e.Path, port.ErrRefused)
	}
	if inAnotherCaseThan(start, rel) {
		return fmt.Errorf("%s differs by case alone from %s, where the tool reads rules, and a disk that folds case gives it to the tool: %w", e.Path, start, port.ErrRefused)
	}
	return nil
}

// startOf is the folder the glob's names all lie in: "." where its first name
// has a wildcard.
func startOf(glob string) string {
	if i := strings.IndexAny(glob, "*?[{"); i >= 0 {
		return path.Dir(glob[:i] + "x")
	}
	return glob
}

// onTheWay reports whether the link at rel may stand for files the glob names:
// it matches, it is on the way to the folder the glob starts in, or it is below
// it. A glob that starts at the root may go through any link.
func onTheWay(start string, g pathglob.Glob, rel string) bool {
	return start == "." || g.Match(rel) || start == rel || strings.HasPrefix(start, rel+"/") || strings.HasPrefix(rel, start+"/")
}

// inAnotherCaseThan reports whether rel begins with the names of start, one of
// them in another case. A rel shorter than start is held to the names it has.
func inAnotherCaseThan(start, rel string) bool {
	want, got := strings.Split(start, "/"), strings.Split(rel, "/")
	other := false
	for i := range min(len(want), len(got)) {
		if !model.SameName(want[i], got[i]) {
			return false
		}
		other = other || want[i] != got[i]
	}
	return other
}

// resolveLink is the Prepare link of the manifest's resolve_from, the folder
// below the config's own folder the tool finds what the config imports in, and
// whether there is one. The folder is the project's, so the path is absolute
// and clean as the sandbox asks.
func resolveLink(m plugin.Tool, root model.Root, dir string) (model.Link, bool) {
	if m.ResolveFrom == nil {
		return model.Link{}, false
	}
	return model.Link{Path: *m.ResolveFrom, Dir: path.Join(string(root), dir, *m.ResolveFrom)}, true
}
