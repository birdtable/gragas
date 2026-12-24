package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// toolsWithPlaces are the tools a binding of book fills from a place.
func toolsWithPlaces(book model.Book) map[string]bool {
	out := map[string]bool{}
	for _, rule := range book.Rules {
		for _, bd := range rule.Bindings {
			if bd.Fills != nil {
				out[bd.Tool] = true
			}
		}
	}
	return out
}

// keptBelow is each file and folder in a tool's folder of the project's presets
// folder, and each entry of the presets folder that is no folder, by its path
// from folder, the one that holds .gragas/.
func keptBelow(repo fs.FS, folder string) ([]string, error) {
	dir := path.Join(folder, ".gragas", presetsDir)
	tools, err := fs.ReadDir(repo, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s could not be listed: %w", dir, err)
	}
	var out []string
	for _, t := range tools {
		if !t.IsDir() {
			out = append(out, path.Join(".gragas", presetsDir, t.Name()))
			continue
		}
		files, err := fs.ReadDir(repo, path.Join(dir, t.Name()))
		if err != nil {
			return out, fmt.Errorf("%s could not be listed: %w", path.Join(dir, t.Name()), err)
		}
		for _, f := range files {
			out = append(out, path.Join(".gragas", presetsDir, t.Name(), f.Name()))
		}
	}
	return out, nil
}

// notHeld is err when it is a run this machine could neither hold nor read,
// which halts a check, and nil for any other.
func notHeld(err error) error {
	if errors.Is(err, port.ErrNotHeld) {
		return err
	}
	return nil
}
