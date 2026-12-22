package root

import (
	"fmt"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Handbook reads the chapters the program carries: no folder is opened.
func (k kitSession) Handbook(name string) (model.Handbook, bool, error) {
	book, found, err := coreapi.Handbook(k.s.p.World.Assets, name)
	if err != nil {
		return book, found, fmt.Errorf("handbook: %w", err)
	}
	return book, found, nil
}
