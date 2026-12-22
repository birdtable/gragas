package store

import (
	"fmt"
	"path/filepath"

	"github.com/birdtable/gragas/internal/host/trust"
)

// CopyFolder makes the folder of the speed copies at dir, absolute and clean,
// when it is not there, this account's alone, and refuses one that is there
// and another account reaches, or a path the walk does not trust, or one that
// lies in a folder of apart: the two things Cache.Dir's wiring holds. mounts
// are the configured mounts the walk trusts. A folder of apart may be spelt
// as a model.Root is, with forward slashes on every system.
func CopyFolder(dir string, mounts, apart []string) error {
	clean := make([]string, len(apart))
	for i, p := range apart {
		clean[i] = filepath.Clean(p)
	}
	root, err := trust.Closed(dir, trust.Subject{Name: "the speed copy's folder", File: "the speed copy's folder", Last: trust.Folder, Bare: true}, trust.Who{Mounts: mounts, Apart: clean})
	if err != nil {
		return fmt.Errorf("closed folder: %w", err)
	}
	if err := root.Close(); err != nil {
		return fmt.Errorf("close root: %w", err)
	}
	return nil
}
