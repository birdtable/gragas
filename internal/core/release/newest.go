package release

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Newest is the highest version, by number, the source holds that its
// withdrawn list does not name and that is none of but, with the notes Versions
// gave for what it left out. The version is "" with no error when the source
// holds no such one. A source whose versions cannot be listed answers the medium's
// error as it is, so the caller says to name the version.
func Newest(ctx context.Context, medium port.Medium, source string, but ...string) (version string, notes []string, err error) {
	versions, notes, err := medium.Versions(ctx, source)
	if err != nil {
		return "", nil, err
	}
	read, err := ReadWithdrawn(ctx, medium, source, model.WithdrawnList{})
	if err != nil {
		return "", nil, fmt.Errorf("choose the newest release of %s: %w", source, err)
	}
	open := slices.DeleteFunc(slices.Clone(versions), func(v string) bool {
		if slices.Contains(but, v) {
			return true
		}
		for _, w := range read.List.Entries {
			if w.Release == v {
				return true
			}
		}
		return false
	})
	return model.Newest(open), notes, nil
}
