package coreapi

import (
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// exampleModule stands in for a project's module where no project is read: a
// release filled with its places' examples, and a pin's places only checked.
const exampleModule = "example.com/project"

// namedPlaces is link.Named, with a folder's import path said under the
// stand-in module until a project's own is read.
func namedPlaces(values map[string]any, declared []model.Place, groups map[string][]string) (map[string]link.Place, error) {
	places, err := link.Named(values, declared, groups)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return link.Importing(places, func(folder string) (string, error) { return path.Join(exampleModule, folder), nil }), nil
}

// placedIn is what a fill needs of the project it is said in: the folder the
// project lies in below the repository's root, and what reads the import path
// of one of its folders, nil where nothing reads a manifest. The zero value is
// no project, at the root.
type placedIn struct {
	folder string
	// unplaced is why folder cannot be told, nil where it is.
	unplaced error
	imports  func(string) (string, error)
}

// standingAt is the project that lies at project below the repository's root. An
// import path is read from the nearest go.mod at or above the folder.
func standingAt(deps port.Dependencies, tree port.Tree, root model.Root, project string) placedIn {
	if deps == nil {
		return placedIn{folder: project}
	}
	return placedIn{folder: project, imports: func(folder string) (string, error) {
		full := path.Join(project, folder)
		below, err := tree.List(root, full, model.Every)
		if err != nil {
			return "", fmt.Errorf("the modules below %s: %w", full, err)
		}
		for _, e := range below {
			if !e.Dir && path.Base(e.Path) == "go.mod" && path.Dir(e.Path) != full {
				return "", fmt.Errorf("%s is a module of its own below %s, so one import path can't name the folder's packages", path.Dir(e.Path), full)
			}
		}
		for dir := full; ; dir = path.Dir(dir) {
			name, err := deps.Module(root, path.Join(dir, "go.mod"))
			switch {
			case err != nil:
				return "", err
			case name != "" && dir == ".":
				return path.Join(name, full), nil
			case name != "":
				return path.Join(name, strings.TrimPrefix(full, dir)), nil
			case dir == ".":
				return "", fmt.Errorf("no go.mod at or above %s names its module", full)
			}
		}
	}}
}
