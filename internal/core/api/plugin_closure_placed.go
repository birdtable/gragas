package coreapi

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/birdtable/gragas/internal/port"
)

// besidePlaced is the project that holds a placed config's folder.
type besidePlaced struct {
	dir    string // the project's folder in the repository, "" for its root
	config string // the config's own file name, already in the scratch folder
}

// copyNamed gives a placed config's read the project's file that glob names
// outright, held to what copyMatches holds a file to. A glob with a wildcard or
// a slash names none. Where a file of that name is beside the config too, the
// two must hold the same bytes: which of them the tool obeys is not told here.
func (c closing) copyNamed(glob string, g pathglob.Glob, entries []model.Entry) error {
	if c.beside == nil || glob == c.beside.config || strings.ContainsAny(glob, "*?[{/\\") {
		return nil
	}
	own, named := path.Join(c.dir, glob), path.Join(c.beside.dir, glob)
	at := func(p string) int {
		return slices.IndexFunc(entries, func(e model.Entry) bool { return e.Path == p })
	}
	i, j := at(named), at(own)
	if i < 0 {
		return nil
	}
	if j >= 0 {
		if given, err := c.sameAsOwn(entries[j], entries[i]); given || err != nil {
			return err
		}
	}
	c.dir = c.beside.dir
	return c.copyMatches(glob, g, entries[i:i+1])
}

// sameAsOwn says whether the file beside the config stands for the project's
// too: both are there with the same bytes, or the project's is deleted. It is
// false where the one beside the config is deleted or no plain file, and where
// the project's is none, which copyMatches passes over; it is an error where the
// two differ.
func (c closing) sameAsOwn(own, named model.Entry) (bool, error) {
	if own.Link || own.Special || own.Dir || named.Link || named.Special || named.Dir {
		return false, nil
	}
	read := func(p string) ([]byte, bool, error) {
		data, err := c.tree.ReadWithin(c.root, p, plugin.MaxFile, port.SoleName)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("the file %s could not be read to mirror: %w", p, err)
		}
		return data, true, nil
	}
	mine, mineThere, err := read(own.Path)
	if err != nil || !mineThere {
		return false, err
	}
	theirs, theirsThere, err := read(named.Path)
	if err != nil || !theirsThere {
		return true, err
	}
	if !bytes.Equal(mine, theirs) {
		return false, fmt.Errorf("%s and %s differ, and the tool may read either: %w", own.Path, named.Path, port.ErrRefused)
	}
	return true, nil
}

// alsoPlaced adds more to what a read places and tells the plugin of, each by its
// path from the folder dir of the config the read is of, after keep, under the
// scratch folder's under. A file outside dir has no such path, so the read is
// refused.
func alsoPlaced(more []plugin.Config, dir, keep, under string, files []model.File, cfg []plugin.Config) ([]model.File, []plugin.Config, error) {
	for _, c := range more {
		at := c.Path
		if dir != "" {
			var in bool
			if at, in = strings.CutPrefix(c.Path, dir+"/"); !in {
				return nil, nil, fmt.Errorf("%s is not in %s, the folder the config is read in", c.Path, dir)
			}
		}
		at = path.Join(keep, at)
		if c.Data == nil || c.Data.Text == nil {
			return nil, nil, fmt.Errorf("%s: the config holds no text", c.Path)
		}
		files = append(files, model.File{Path: path.Join(under, at), Data: []byte(*c.Data.Text)})
		cfg = append(cfg, plugin.Config{Path: at, Data: c.Data})
	}
	return files, cfg, nil
}
