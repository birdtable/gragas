package model

// The one reading of a release's version: core/release's bump reads the last
// tag's version and the one identity declares with it, and host/git's medium
// names and orders a versions folder's releases with it, so a version one
// takes the other takes too, and both order versions the same way.

import (
	"errors"
	"fmt"

	"github.com/Masterminds/semver/v3"
)

// ReleaseVersion is the version of a release, major.minor.patch: a semantic
// version with no prerelease or build part, since the engine publishes none.
type ReleaseVersion struct {
	Major, Minor, Patch uint64
}

// ParseReleaseVersion reads a release's version, "major.minor.patch", by
// semver's strict reading: three numbers, no sign, no "v" and no zero before
// a digit. A prerelease or build part is refused.
func ParseReleaseVersion(s string) (ReleaseVersion, error) {
	v, err := semver.StrictNewVersion(s)
	if err != nil {
		return ReleaseVersion{}, fmt.Errorf("version %q is not major.minor.patch: %w", s, err)
	}
	if v.Prerelease() != "" || v.Metadata() != "" {
		return ReleaseVersion{}, fmt.Errorf("version %q is not major.minor.patch: %w", s, errNoRelease)
	}
	return ReleaseVersion{Major: v.Major(), Minor: v.Minor(), Patch: v.Patch()}, nil
}

// errNoRelease is a semantic version with a prerelease or build part.
var errNoRelease = errors.New("a release has no prerelease or build part")

// Compare orders v before w by semver's order, which for a release is by
// major, then minor, then patch, each a number: -1, 0 or +1.
func (v ReleaseVersion) Compare(w ReleaseVersion) int {
	return semver.New(v.Major, v.Minor, v.Patch, "", "").Compare(semver.New(w.Major, w.Minor, w.Patch, "", ""))
}

// String is v as major.minor.patch, the text ParseReleaseVersion read.
func (v ReleaseVersion) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}
