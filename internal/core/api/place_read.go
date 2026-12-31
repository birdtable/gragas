package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// placedNow reads what is at each path a file is or was placed at. A link, a
// file with a second name, a folder and a file over a release file's bound are
// answered as refused, each with why: a write would go through them, or lose
// what they hold.
func placedNow(tree port.Tree, root model.Root, folder string, files []project.PlaceFile, held []model.LockFile, roots map[string]string) (map[string][]byte, []model.Input, []project.PlaceRefusal, error) {
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path())
	}
	for _, h := range held {
		if project.Placed(h.Path) || roots[h.Path] != "" {
			paths = append(paths, h.Path)
		}
	}
	slices.Sort(paths)
	have := map[string][]byte{}
	var inputs []model.Input
	var refused []project.PlaceRefusal
	for _, at := range slices.Compact(paths) {
		shown := path.Join(folder, at)
		data, there, why, err := readPlaced(tree, root, shown)
		switch {
		case err != nil:
			return nil, nil, nil, err
		case why != "":
			refused = append(refused, project.PlaceRefusal{Path: shown, Why: why})
		case !there:
			inputs = append(inputs, model.Input{Path: shown})
		default:
			have[at] = data
			inputs = append(inputs, model.Input{Path: shown, Digest: apply.DigestBytes(data)})
		}
	}
	return have, inputs, refused, nil
}

// readPlaced is what is at a placed path, and whether anything is. why is not
// "" where it is no file gragas placed, and says so.
func readPlaced(tree port.Tree, root model.Root, at string) (data []byte, there bool, why string, err error) {
	data, err = tree.ReadWithin(root, at, release.MaxFile, port.SoleName)
	switch {
	case err == nil:
		return data, true, "", nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, "", nil
	}
	if why = notPlain(tree, root, at, err); why != "" {
		return nil, true, why, nil
	}
	return nil, false, "", fmt.Errorf("%s could not be read: %w", at, err)
}

// notPlain is why what is at a placed path is no file gragas placed, "" when
// err is the read's own failure.
func notPlain(tree port.Tree, root model.Root, at string, err error) string {
	switch {
	case errors.Is(err, port.ErrOutside):
		return "is a link, or lies below one, and gragas places no file through a link"
	case errors.Is(err, port.ErrManyNames):
		return "has a second name, by a hard link, and gragas places no file through one"
	case errors.Is(err, pluginbundle.ErrOverBound):
		return "is larger than any file of a release, so gragas did not place it"
	}
	if e, serr := tree.Stat(root, at); serr == nil && e.Dir {
		return "is a folder, and gragas did not place it"
	}
	return ""
}
