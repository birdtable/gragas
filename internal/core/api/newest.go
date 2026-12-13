package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/port"
)

// NewestRelease is the highest version of the source that its withdrawn list
// does not name, read through the storage medium, and the notes of what the
// medium left out. "" with no error means the source holds no such release; a
// source whose versions are not listed answers the medium's error, which names
// the form that states a version.
func NewestRelease(ctx context.Context, p port.Ports, source string) (version string, notes []string, err error) {
	return release.Newest(ctx, p.Medium, source)
}
