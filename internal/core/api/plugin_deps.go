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
	// missing is the folder looked at first, set where no folder up to the
	// root holds a resolve_from.
	missing string
	// below is the config's folder where missing is set and it is a folder of
	// the project below the root.
	below string
}

// linksDeps is whether a read of m's tool has the project's resolve_from linked into its folder, which raises the
// read to the sandboxed level: a dependency folder holds code the tool loads. It does not where the manifest states
// that its config loads no code and that the config's rules are files of their own: gragas reads each of those itself
// and hands the plugin its text, so the tool loads nothing from the folder. A manifest that leaves config_loads_code
// out keeps the link.
func linksDeps(m plugin.Tool) bool {
	if m.ResolveFrom == nil {
		return false
	}
	return loadsCode(m) || m.Config == nil || m.Config.RuleFiles == nil
}

// linksFor are the links for a config in dir, one function for a check's read
// and for a record, so the two load from the same folders. ok is false for a
// plugin that links none (linksDeps). err is a folder of the walk that cannot
// be listed.
func linksFor(tree port.Tree, m plugin.Tool, root model.Root, dir string) (depLinks, bool, error) {
	if !linksDeps(m) {
		return depLinks{}, false, nil
	}
	at, held, err := depsAt(tree, m, root, dir)
	if err != nil {
		return depLinks{}, false, err
	}
	l, ok := resolveLink(m, root, at[0])
	if !ok {
		return depLinks{}, false, nil
	}
	out := depLinks{resolve: l}
	if !held {
		out.missing = path.Join(dir, l.Path)
		// a placed file's folder is gragas's own: the step there is the project's
		if dir != "." && !slices.Contains(strings.Split(dir, "/"), ".gragas") {
			out.below = dir
		}
	}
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
// dir alone where none does, so the sandbox refuses it, and held is false. The
// walk goes
// down from the root and enters folders alone, so it takes no step through a
// link; a dir behind one counts as the folder above the link. A folder of the
// walk, or on the way to a resolve_from, that cannot be listed is an error, and
// so is a name that differs from the disk's by case alone: what stands there is
// not known, and the config must not be judged by another folder's packages.
func depsAt(tree port.Tree, m plugin.Tool, root model.Root, dir string) (found []string, held bool, err error) {
	if m.ResolveFrom == nil || tree == nil {
		return []string{dir}, true, nil
	}
	view, err := tree.FS(root)
	if err != nil {
		return nil, false, fmt.Errorf("the project's folders cannot be listed for %s: %w", *m.ResolveFrom, err)
	}
	var steps []string
	if dir != "" {
		steps = strings.Split(dir, "/")
	}
	at, holds := ".", []string(nil)
	for i := 0; ; i++ {
		here, err := stands(view, at, *m.ResolveFrom)
		if err != nil {
			return nil, false, err
		}
		if here {
			holds = append(holds, path.Join(at))
		}
		if i == len(steps) {
			break
		}
		e, err := namedIn(view, at, steps[i], *m.ResolveFrom)
		if err != nil {
			return nil, false, err
		}
		if e == nil || !e.IsDir() {
			break
		}
		at = path.Join(at, steps[i])
	}
	switch {
	case len(holds) > 0:
		slices.Reverse(holds)
		return holds, true, nil
	case at == path.Join(".", dir):
		return []string{dir}, false, nil
	}
	return []string{path.Join(at)}, false, nil
}

// stands is whether something stands at p below the folder at, reached through
// folders alone: a link at p itself stands there too, for the sandbox to judge.
func stands(view fs.FS, at, p string) (bool, error) {
	steps := strings.Split(p, "/")
	for i, step := range steps {
		e, err := namedIn(view, at, step, p)
		if err != nil || e == nil || (i < len(steps)-1 && !e.IsDir()) {
			return false, err
		}
		at = path.Join(at, step)
	}
	return true, nil
}

// namedIn is the entry name of the folder at, nil when there is none. It
// refuses a folder that cannot be listed, and an entry that is name on a file
// system that folds case and not on one that does not; resolveFrom names what
// was looked for.
func namedIn(view fs.FS, at, name, resolveFrom string) (fs.DirEntry, error) {
	list, err := fs.ReadDir(view, at)
	if err != nil {
		return nil, fmt.Errorf("the folder %q cannot be listed for %s: %w", at, resolveFrom, err)
	}
	if i := slices.IndexFunc(list, func(e fs.DirEntry) bool { return e.Name() == name }); i >= 0 {
		return list[i], nil
	}
	if i := slices.IndexFunc(list, func(e fs.DirEntry) bool { return model.SameName(e.Name(), name) }); i >= 0 {
		return nil, fmt.Errorf("%q stands where %q is looked for, for %s, and only some file systems read the two as one name", path.Join(at, list[i].Name()), name, resolveFrom)
	}
	return nil, nil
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
			// A link that does not say where it leads counts as leading out.
			to, ok := errors.AsType[*model.LinkedError](err)
			if !ok || !slices.Contains(strings.Split(to.To, "/"), path.Base(l.Dir)) {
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
// of it where sc has the project's shape, with sc's folder as the one a step
// may write. Release takes sc.
func (d depLinks) within(sc model.Scratch) model.Scratch {
	if d.under != "" {
		sc.Made = sc.Dir
		sc.Dir = path.Join(sc.Dir, d.under)
		sc.Root = model.Root(sc.Dir)
	}
	return sc
}

// fromTop is d for a run at the top of a scratch folder of the project's
// shape: each dependency folder lies where the project has it.
func (d depLinks) fromTop(root model.Root) depLinks {
	d.under = ""
	if d.resolve != (model.Link{}) {
		if at, ok := strings.CutPrefix(d.resolve.Dir, strings.TrimSuffix(string(root), "/")+"/"); ok {
			d.resolve.Path = at
		}
	}
	return d
}

// saidOf is err with the link into the project that a sandboxed read does not
// reach, where there is one.
func (d depLinks) saidOf(tree port.Tree, root model.Root, err error) error {
	if to := intoProject(tree, root, d); to != "" {
		return fmt.Errorf("%w; %s is a link into the project's own files, which a sandboxed read does not reach, and that may be why", err, to)
	}
	return err
}

// notInstalled is a read or a record whose packages are in no folder, from the
// config's own up to the root.
type notInstalled struct {
	at, below string
	err       error
}

// installIn is the step of notInstalled below the root, which installThem does
// not say again.
const installIn = "; install the project's packages in "

func (e *notInstalled) Error() string {
	out := fmt.Sprintf("packages not installed: there is no folder %q, nor one in a folder above it up to the project's root", e.at)
	if e.below != "" {
		out += installIn + e.below
	}
	return out
}

// Unwrap is port.ErrNoPackages and the sandbox's error.
func (e *notInstalled) Unwrap() []error { return []error{port.ErrNoPackages, e.err} }

// unmade is err, a scratch folder that could not be made, said as packages not
// installed where that is why.
func (d depLinks) unmade(err error) error {
	if d.missing == "" || !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return &notInstalled{at: d.missing, below: d.below, err: err}
}
