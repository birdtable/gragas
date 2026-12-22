package store

import (
	"fmt"

	"github.com/birdtable/gragas/internal/host/trust"
)

// CopyFolder makes the folder of the speed copies at dir, absolute and clean,
// when it is not there, this account's alone, and refuses one that is there
// and another account reaches, or a path the walk does not trust, or one that
// lies in a folder of apart: the two things Cache.Dir's wiring holds. mounts
// are the configured mounts the walk trusts.
func CopyFolder(dir string, mounts, apart []string) error {
	root, err := trust.Closed(dir, trust.Subject{Name: "the speed copy's folder", File: "the speed copy's folder", Last: trust.Folder, Bare: true}, trust.Who{Mounts: mounts, Apart: apart})
	if err != nil {
		return fmt.Errorf("closed folder: %w", err)
	}
	if err := root.Close(); err != nil {
		return fmt.Errorf("close root: %w", err)
	}
	return nil
}
