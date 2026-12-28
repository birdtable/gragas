package coreapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/port"
)

// UnlistedSSH is what may be true of source, whose versions could not be
// listed, when it is an ssh:// one: a fetch from it may ask the account's ssh
// agent and the listing does not, so a source a person can fetch from may still
// not be listed. It is one cause of several, so the listing's own error is said
// before it. "" for a source of another kind. The way round is the caller's to
// say.
func UnlistedSSH(source string) string {
	if !strings.HasPrefix(source, "ssh://") {
		return ""
	}
	return "a key that only your ssh agent holds can't be used to list the versions of an ssh:// source yet"
}

// ListingMend is the line that mends err, a listing that failed, where the
// adapter that refused it gave one, as for a program the settings do not name
// or a host whose key is not known, and "" where it gave none.
func ListingMend(err error) string {
	if r, ok := AsRefusal(err); ok {
		return r.Hint()
	}
	return ""
}

// NewestRelease is the highest version of the source that its withdrawn list
// does not name and that is none of but, read through the storage medium, and
// the notes of what the medium left out. "" with no error means the source holds no such release; a
// source the medium cannot read or reach, or one that is neither a versions
// folder nor a git repository, answers the medium's error.
func NewestRelease(ctx context.Context, p port.Ports, source string, but ...string) (version string, notes []string, err error) {
	version, notes, err = release.Newest(ctx, p.Medium, source, but...)
	if err != nil {
		return "", nil, fmt.Errorf("the newest release of %s: %w", source, err)
	}
	return version, notes, nil
}
