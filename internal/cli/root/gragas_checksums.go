package root

// The file of sums init and upgrade take in --gragas-checksums.

import (
	"errors"
	"fmt"
	"path/filepath"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// checksumsFile reads what --gragas-checksums names, nil for "". A path that
// reads as a login is refused before anything is opened, so no error holds it.
func (s *session) checksumsFile(file string) ([]byte, error) {
	if file == "" {
		return nil, nil
	}
	if why := coreapi.AddressTyped([]string{"--gragas-checksums", file}); why != "" {
		return nil, errors.New(why)
	}
	dir, err := s.p.World.Tree.Open(filepath.Dir(file))
	if err != nil {
		return nil, fmt.Errorf("--gragas-checksums: the file could not be opened: %w", err)
	}
	data, err := s.p.World.Tree.ReadWithin(dir, filepath.Base(file), model.ChecksumsLimit, port.AnyName)
	if err != nil {
		return nil, fmt.Errorf("--gragas-checksums: the file could not be read: %w", err)
	}
	return data, nil
}
