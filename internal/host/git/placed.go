package git

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// filled is whether folder, the place of a release in the releases cache,
// holds one. A folder with nothing in it is no release: a removal that emptied
// it and could not remove the folder itself, as one held open on Windows,
// leaves it, and it is not fetched, never a release with another fingerprint.
func (g *Git) filled(folder string) (bool, error) {
	info, err := os.Lstat(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, g.failed("the releases cache could not be read", err)
	case !info.IsDir():
		return false, g.failed("the releases cache holds what it does not hold", fmt.Errorf("%s is not a folder", folder))
	}
	entries, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, g.failed("the releases cache could not be read", err)
	}
	return len(entries) > 0, nil
}

// dropEmpty removes the folder a release is about to be placed at when it is
// there with nothing in it, since unpack replaces no folder. The removal is of
// an empty folder alone, so one another run filled meanwhile stays, and unpack
// keeps it.
func (g *Git) dropEmpty(cache *os.Root, name, folder string) error {
	err := cache.Remove(filepath.Join(name, filepath.Base(folder)))
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if there, ferr := g.filled(folder); there || ferr != nil {
		return ferr
	}
	return g.failed("the empty folder "+folder+" could not be removed from the releases cache", err)
}
