package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// maxPackageFile bounds a package.json read for its version.
const maxPackageFile = 1 << 20

// errUnkeyed is a resolve_from folder that nothing in the manifest keys.
var errUnkeyed = errors.New("what the tool loads from cannot be keyed")

// errPinned is a package the manifest's install line pins that is not below
// its resolve_from as pinned.
var errPinned = errors.New("the installed packages are not the ones the plugin pins")

// provedFolder is what a proof links for m, the folder of its resolve_from
// below root, where the run finds the tool itself, and the packages its
// install line pins as they are found there, sorted, which the cells are
// keyed by. A manifest with no resolve_from has neither. A pinned package
// that is missing, or at another version than the pin, is errPinned naming
// it: a cell proven beside it would be keyed by what was not there. An install
// line that pins nothing, or leaves a part for gragas to fill, is errUnkeyed.
//
// Only the pinned packages are keyed. A package one of them pulls in, one the
// line names with no version, and a file changed by hand below the folder
// change no key. The folder is linked at the isolated level too, unlike for a
// config read: a proof's examples are gragas's own placements, and the level
// is the person's to name (ProveAsk.LevelNamed).
func provedFolder(tree port.Tree, root model.Root, m plugin.Tool) (model.Link, []string, error) {
	link, ok := resolveLink(m, root, "")
	if !ok {
		return link, nil, nil
	}
	var words []string
	if m.Wiring != nil {
		words = m.Wiring.Install
	}
	var found []string
	for _, word := range words {
		if strings.Contains(word, "{") {
			return model.Link{}, nil, fmt.Errorf("%w: the install line's %s is for gragas to fill, and it has no pin to fill it from", errUnkeyed, word)
		}
		at := strings.LastIndex(word, "@")
		if strings.HasPrefix(word, "-") || at < 0 {
			continue
		}
		if at == 0 {
			return model.Link{}, nil, fmt.Errorf("%w: the install line names %s with no version", errUnkeyed, word)
		}
		name, pin := word[:at], word[at+1:]
		if err := proof.Confine(name); err != nil {
			return model.Link{}, nil, fmt.Errorf("the install line pins \"%s\": %w", model.ShownApart(name), err)
		}
		got, err := packageVersion(tree, root, path.Join(link.Path, name))
		if errors.Is(err, fs.ErrNotExist) {
			return model.Link{}, nil, fmt.Errorf("%w: %s %s is not below %s", errPinned, name, pin, link.Path)
		}
		if err != nil {
			return model.Link{}, nil, fmt.Errorf("read the version of %s below %s: %w", name, link.Path, err)
		}
		if got != pin {
			return model.Link{}, nil, fmt.Errorf("%w: %s is pinned at %s and %s is below %s", errPinned, name, pin, model.ShownApart(got), link.Path)
		}
		found = append(found, name+"@"+got)
	}
	if len(found) == 0 {
		return model.Link{}, nil, fmt.Errorf("%w: the plugin names resolve_from %s and its install line pins no package", errUnkeyed, link.Path)
	}
	slices.Sort(found)
	return link, found, nil
}

// packageVersion is the version member of the package.json in dir, below
// root. dir may be a link that stays inside root, as a package manager's
// store makes it.
func packageVersion(tree port.Tree, root model.Root, dir string) (string, error) {
	at, err := tree.OpenIn(root, dir)
	if err != nil {
		return "", err
	}
	data, err := tree.ReadWithin(at, "package.json", maxPackageFile, port.AnyName)
	if err != nil {
		return "", err
	}
	v, err := canon.Decode(data)
	if err != nil {
		// canon's detail can quote a key of the file, so it is not said
		if ce, ok := errors.AsType[*canon.Error](err); ok {
			err = &canon.Error{Kind: ce.Kind, Offset: ce.Offset}
		}
		return "", fmt.Errorf("its package.json: %w", err)
	}
	o, ok := v.(canon.Object)
	var s canon.String
	if ok {
		s, ok = o["version"].(canon.String)
	}
	if !ok {
		return "", errors.New("its package.json names no version")
	}
	return string(s), nil
}
