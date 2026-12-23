package coreapi

// The release folder as a package: the finished files held to what an
// installer takes as it stands (release.Package).

import (
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// holdsPackage holds the finished files of a release to pkg.
func holdsPackage(pkg release.Package, files []model.File) error {
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return installRefusal(pkg.Holds(paths, func(at string) ([]byte, error) {
		return files[slices.Index(paths, at)].Data, nil
	}))
}

// installRefusal is release.Package's refusal as a release's plan ends on it.
func installRefusal(err error) error {
	if err == nil {
		return nil
	}
	if r, ok := errors.AsType[*release.Refused](err); ok {
		return &release.Refusal{
			Msg:  refusedSaid(r, loginsSaid).Msg,
			Hint: "change it in the rulebook, or in the owner's folder it comes from, then run this again", Advice: true,
		}
	}
	return fmt.Errorf("make the release a package: %w", err)
}
