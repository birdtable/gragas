package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// depLinks are the dependency folders linked for a config, and where in the
// scratch folder the run is.
type depLinks struct {
	resolve model.Link
	above   []model.Link
	// under is the folder of the scratch folder the run is in: empty, unless
	// two folders or more hold dependencies, when the scratch folder is laid
	// out as the project is, so the tool's own search finds each of them.
	under string
}

// linksFor are the links for a config in dir, one function for a check's read
// and for a record, so the two load from the same folders. ok is false for a
// plugin that names no resolve_from. err is a folder of the walk that cannot
// be listed.
func linksFor(tree port.Tree, m plugin.Tool, root model.Root, dir string) (depLinks, bool, error) {
	at, err := depsAt(tree, m, root, dir)
	if err != nil {
		return depLinks{}, false, err
	}
	l, ok := resolveLink(m, root, at[0])
	if !ok {
		return depLinks{}, false, nil
	}
	out := depLinks{resolve: l}
	if len(at) == 1 {
		return out, true, nil
	}
	out.under = dir
	out.resolve.Path = path.Join(at[0], l.Path)
	for _, d := range at[1:] {
		up, _ := resolveLink(m, root, d)
		up.Path = path.Join(d, up.Path)
		out.above = append(out.above, up)
	}
	return out, true, nil
}

// depsAt are the folders whose resolve_from is linked for a config in dir: dir
// and each folder above it, up to the root, that holds one, nearest first, and
// dir alone where none does, so the sandbox refuses naming it. The walk goes
// down from the root and enters folders alone, so it takes no step through a
// link; a dir behind one counts as the folder above the link. A folder of the
// walk that cannot be listed is an error: what it holds is not known, and the
// config must not be judged by another folder's packages.
func depsAt(tree port.Tree, m plugin.Tool, root model.Root, dir string) ([]string, error) {
	if m.ResolveFrom == nil || tree == nil {
		return []string{dir}, nil
	}
	view, err := tree.FS(root)
	if err != nil {
		return nil, fmt.Errorf("the project's folders cannot be listed for %s: %w", *m.ResolveFrom, err)
	}
	var steps []string
	if dir != "" {
		steps = strings.Split(dir, "/")
	}
	at, holds := ".", []string(nil)
	for i := 0; ; i++ {
		list, err := fs.ReadDir(view, at)
		if err != nil {
			return nil, fmt.Errorf("the folder %q cannot be listed for %s: %w", at, *m.ResolveFrom, err)
		}
		if stands(view, at, *m.ResolveFrom) {
			holds = append(holds, path.Join(at))
		}
		if i == len(steps) {
			break
		}
		if !slices.ContainsFunc(list, func(e fs.DirEntry) bool { return e.Name() == steps[i] && e.IsDir() }) {
			break
		}
		at = path.Join(at, steps[i])
	}
	switch {
	case len(holds) > 0:
		slices.Reverse(holds)
		return holds, nil
	case at == path.Join(".", dir):
		return []string{dir}, nil
	}
	return []string{path.Join(at)}, nil
}

// stands is whether something stands at p below the folder at, reached through
// folders alone: a link at p itself stands there too, for the sandbox to judge.
func stands(view fs.FS, at, p string) bool {
	steps := strings.Split(p, "/")
	for i, step := range steps {
		list, err := fs.ReadDir(view, at)
		if err != nil {
			return false
		}
		if !slices.ContainsFunc(list, func(e fs.DirEntry) bool {
			return e.Name() == step && (i == len(steps)-1 || e.IsDir())
		}) {
			return false
		}
		at = path.Join(at, step)
	}
	return true
}

// intoProject is the first package in a linked dependency folder that is a link
// into the project's own files, as a workspace keeps its own packages; empty
// when there is none. Such a link is never granted: the tree would then choose
// what the tool may read. A link into a dependency folder, as pnpm makes, leads
// into what is linked.
func intoProject(tree port.Tree, root model.Root, links depLinks) string {
	if tree == nil || links.resolve == (model.Link{}) {
		return ""
	}
	view, err := tree.FS(root)
	if err != nil {
		return ""
	}
	for _, l := range append([]model.Link{links.resolve}, links.above...) {
		from, ok := strings.CutPrefix(l.Dir, strings.TrimSuffix(string(root), "/")+"/")
		if !ok {
			continue
		}
		for _, name := range packagesIn(view, from) {
			at := path.Join(from, name)
			_, err := tree.Within(root, path.Join(string(root), at))
			if !errors.Is(err, port.ErrLinked) {
				continue
			}
			_, to, _ := strings.Cut(err.Error(), port.ErrLinked.Error()+" to ")
			if !slices.Contains(strings.Split(to, "/"), path.Base(l.Dir)) {
				return at
			}
		}
	}
	return ""
}

// packagesIn are the names in the dependency folder from, a scope's by both of
// its parts.
func packagesIn(view fs.FS, from string) []string {
	list, err := fs.ReadDir(view, from)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range list {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "@") {
			names = append(names, e.Name())
			continue
		}
		scoped, err := fs.ReadDir(view, path.Join(from, e.Name()))
		if err != nil {
			continue
		}
		for _, s := range scoped {
			names = append(names, path.Join(e.Name(), s.Name()))
		}
	}
	return names
}

// within is the scratch folder the run is in: sc itself, or the config's folder
// of it where sc has the project's shape. Release takes sc.
func (d depLinks) within(sc model.Scratch) model.Scratch {
	if d.under != "" {
		sc.Dir = path.Join(sc.Dir, d.under)
		sc.Root = model.Root(sc.Dir)
	}
	return sc
}

// saidOf is err with the link into the project that a sandboxed read does not
// reach, where there is one.
func (d depLinks) saidOf(tree port.Tree, root model.Root, err error) error {
	if to := intoProject(tree, root, d); to != "" {
		return fmt.Errorf("%w; %s is a link into the project's own files, which a sandboxed read does not reach", err, to)
	}
	return err
}
