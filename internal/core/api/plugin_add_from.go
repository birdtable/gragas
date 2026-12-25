package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// LocalSource is what the lock records for a bundle added from a folder
// outside the project: where it lay on one person's machine is not a thing a
// project commits. So it is for one inside whose path may hold a login.
const LocalSource = "local"

// PluginAddFrom is PluginAdd of the bundle in the folder dir. The plugin is
// named by the layout of the folder the Tree opened, <name>/<version>, as
// plugin test reads it, so the host's own spelling of dir is never parsed. The
// lock records the source as "file:" and the folder's slash path relative to
// the project (ask.Root), or LocalSource (bundleSource): never an
// absolute path, which would put one person's home folder in a file the
// project commits. The folder is read through the Tree port, each file only
// after its size is known to be within the bound its name has
// (pluginbundle.Bounds.Own) and the bundle's total, and then by a read that
// takes no more than that bound and one byte, so a file that grows between the
// check and the read is refused, not read whole. A link, a hard-linked file or
// a file that is not regular is refused by the port or here, never followed.
// The add approves nothing: the plan says so and names plugin approve. In a
// project whose plugins are the rulebook's it pins, the add is refused before
// the folder is opened (addedElsewhere).
func PluginAddFrom(ctx context.Context, p port.Ports, dir string, ask model.ChangeAsk) (*Change, *model.Refusal, error) {
	if r, err := addedElsewhere(ctx, p, ask, toType("gragas plugin approve --from-lock")); r != nil || err != nil {
		return nil, r, err
	}
	add, err := addAskFrom(p, dir, ask)
	if err != nil {
		return nil, nil, unreadNotReady(maskedRefusal(p.Owned, ask.NamesFile, err))
	}
	return PluginAdd(ctx, p, add)
}

// addAskFrom is the add of the bundle in the folder dir, read whole.
func addAskFrom(p port.Ports, dir string, ask model.ChangeAsk) (PluginAddAsk, error) {
	root, name, err := openTyped(p.Tree, "bundle", dir)
	if err != nil {
		return PluginAddAsk{}, err
	}
	folder := path.Clean(string(root))
	ref, err := refOfFolder(folder, dir, name)
	if err != nil {
		return PluginAddAsk{}, err
	}
	// Any other name is said here as it was typed: the judge of the bundle
	// says it escaped, and the names list does not find it there. A version
	// with a leading zero is for the judge to refuse by name.
	if !pluginbundle.NameFormed(ref.Name) || !pluginbundle.VersionShaped(ref.Version) {
		return PluginAddAsk{}, noPluginsFolder(name)
	}
	in := p
	in.Tree = typedTree{Tree: p.Tree, dir: dir}
	source, err := bundleSource(in, ask.Root, folder, name)
	if err != nil {
		return PluginAddAsk{}, err
	}
	bounds := pluginbundle.DefaultBounds().Held()
	files, err := readBundleFolder(in, root, name, bounds)
	if err != nil {
		return PluginAddAsk{}, err
	}
	return PluginAddAsk{Ask: ask, Ref: ref, Source: source, Files: files, Bounds: bounds}, nil
}

// typedFolder opens the folder dir as a person typed it, and answers what a
// refusal calls it, also when it does not open: dir, or for one typed as an
// address that may not be shown (model.SecretFault), why it is not. The error
// is the tree's, for such an address without its name.
func typedFolder(tree port.Tree, dir string) (root model.Root, name string, err error) {
	root, err = tree.Open(dir)
	return root, shownFolder(dir), folderCause(dir, err)
}

// shownFolder is what an answer or a refusal calls the folder typed as dir. A
// folder below one that starts with an @ is not shown either: vendor/@team/p
// reads the same as made-up/@host.example/r, an address with a login.
func shownFolder(dir string) string {
	if fault := model.SecretFault(dir); fault != "" {
		return "(not shown: it " + fault + "; name a folder here, never an address)"
	}
	return dir
}

// typedTree is a tree for what is read of the folder typed as dir once it is
// open: an error of a read is what folderCause says of it.
type typedTree struct {
	port.Tree
	dir string
}

func (t typedTree) Read(root model.Root, p string) ([]byte, error) {
	data, err := t.Tree.Read(root, p)
	return data, folderCause(t.dir, err)
}

func (t typedTree) ReadWithin(root model.Root, p string, max int64, names port.Names) ([]byte, error) {
	data, err := t.Tree.ReadWithin(root, p, max, names)
	return data, folderCause(t.dir, err)
}

func (t typedTree) Stat(root model.Root, p string) (model.Entry, error) {
	e, err := t.Tree.Stat(root, p)
	return e, folderCause(t.dir, err)
}

func (t typedTree) OpenIn(root model.Root, dir string) (model.Root, error) {
	in, err := t.Tree.OpenIn(root, dir)
	return in, folderCause(t.dir, err)
}

func (t typedTree) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	es, err := t.Tree.List(root, dir, scope)
	return es, folderCause(t.dir, err)
}

func (t typedTree) Within(root model.Root, abs string) (string, error) {
	rel, err := t.Tree.Within(root, abs)
	return rel, folderCause(t.dir, err)
}

// refOfFolder is the plugin that the opened folder is of, by the last two names
// of its path. A folder with no such two is refused, by its shown name, and so
// is one typed as an address, dir, that has a login in them.
func refOfFolder(folder, dir, shown string) (model.PluginRef, error) {
	ref := model.PluginRef{Name: path.Base(path.Dir(folder)), Version: path.Base(folder)}
	none := ref.Name == "." || ref.Name == "/" || ref.Version == "." || ref.Version == "/"
	if none || model.SecretFault(dir) != "" && model.SecretFault(ref.Name+"/"+ref.Version) != "" {
		return model.PluginRef{}, noPluginsFolder(shown)
	}
	return ref, nil
}

// noPluginsFolder is the refusal of a folder that is no plugin's, by its shown
// name.
func noPluginsFolder(shown string) error {
	return fmt.Errorf("the folder %s is not <name>/<version>: name the version's folder of the plugin", shown)
}

// openTyped is typedFolder, its error a sentence in which what names the
// folder.
func openTyped(tree port.Tree, what, dir string) (model.Root, string, error) {
	root, name, err := typedFolder(tree, dir)
	if err != nil {
		return "", name, fmt.Errorf("the %s %s could not be opened: %w", what, name, err)
	}
	return root, name, nil
}

// bundleSource is what the lock records of the folder: "file:" and its path
// relative to the project in slash form, or LocalSource outside it and for a
// path that fileFault refuses. shown names the folder in a refusal.
func bundleSource(p port.Ports, project model.Root, folder, shown string) (string, error) {
	if folder == path.Clean(string(project)) {
		return "file:.", nil
	}
	rel, err := p.Tree.Within(project, folder)
	switch {
	case err == nil && fileFault(rel) == "":
		return "file:" + rel, nil
	case err == nil, errors.Is(err, port.ErrOutside):
		return LocalSource, nil
	}
	return "", fmt.Errorf("where the bundle %s lies in the project could not be told: %w", shown, err)
}

// readBundleFolder reads every file of the opened folder, by path below it, sorted.
func readBundleFolder(p port.Ports, root model.Root, dir string, b pluginbundle.Bounds) ([]model.File, error) {
	return readBundleBelow(p, root, "", dir, b)
}

// readBundleBelow reads every file below the folder sub of root ("" being
// root itself), each by its path below sub, sorted, as readBundleFolder does:
// dir names the folder in a refusal. A sub that is not there is the List
// port's error, which matches fs.ErrNotExist.
func readBundleBelow(p port.Ports, root model.Root, sub, dir string, b pluginbundle.Bounds) ([]model.File, error) {
	es, err := p.Tree.List(root, sub, model.Every)
	if err != nil {
		return nil, fmt.Errorf("the bundle %s could not be listed: %w", dir, err)
	}
	var files []model.File
	var total, listed int64
	for _, e := range es {
		if e.Dir {
			continue
		}
		rel := e.Path
		if sub != "" {
			var ok bool
			if rel, ok = strings.CutPrefix(e.Path, sub+"/"); !ok {
				return nil, fmt.Errorf("%s was listed below %s and is not in it", e.Path, dir)
			}
		}
		if e.Special || e.Link {
			return nil, fmt.Errorf("%s of %s is not a regular file, and is not read", rel, dir)
		}
		if e.Size > b.Own(rel) {
			return nil, fmt.Errorf("%s is %d bytes, over the %d it may hold, and was not read: %w", rel, e.Size, b.Own(rel), pluginbundle.ErrOverBound)
		}
		if listed += e.Size; listed > b.Total {
			return nil, fmt.Errorf("the bundle holds over the %d bytes a bundle may, and was not read further: %w", b.Total, pluginbundle.ErrOverBound)
		}
		data, err := p.Tree.ReadWithin(root, e.Path, b.Own(rel), port.SoleName)
		if err != nil {
			return nil, fmt.Errorf("%s of %s could not be read: %w", rel, dir, err)
		}
		if total += int64(len(data)); total > b.Total {
			return nil, fmt.Errorf("the bundle holds over the %d bytes a bundle may, and was not read further: %w", b.Total, pluginbundle.ErrOverBound)
		}
		files = append(files, model.File{Path: rel, Data: data})
	}
	slices.SortFunc(files, func(a, c model.File) int { return strings.Compare(a.Path, c.Path) })
	return files, nil
}
