package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/birdtable/go-files/confine"
)

// removeFile removes the file, link or empty folder at path through go-files'
// confine, which holds what differs by system: on Windows it waits out another
// process's hold and removes a read-only file. A path that is not there is
// fs.ErrNotExist.
func removeFile(path string) error {
	return inParent(path, confine.Remove)
}

// removeTree removes path and everything beneath it through confine. A path
// that is not there, or whose folder is not, is no error.
func removeTree(path string) error {
	if err := inParent(path, confine.RemoveAll); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// inParent runs remove on path's last name, in a root opened on its folder.
func inParent(path string, remove func(*os.Root, string) error) (err error) {
	path = filepath.Clean(path)
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("open the folder of %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if err := remove(root, filepath.Base(path)); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}
