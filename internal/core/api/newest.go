package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/port"
)

// NewestRelease is the highest version of the source that its withdrawn list
// does not name, read through the storage medium, and the notes of what the
// medium left out. "" with no error means the source holds no such release; a
// source the medium cannot read or reach, or one that is neither a versions
// folder nor a git repository, answers the medium's error.
func NewestRelease(ctx context.Context, p port.Ports, source string) (version string, notes []string, err error) {
	version, notes, err = release.Newest(ctx, p.Medium, source)
	if err != nil {
		return "", nil, fmt.Errorf("the newest release of %s: %w", source, err)
	}
	return version, notes, nil
}
