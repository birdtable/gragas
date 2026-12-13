package coreapi_test

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
)

// TestTheBundlePathIsTheReleasesOwn: the api keeps its own name for where a
// release holds its bundle, so no release type is in its result types, and it
// is the one the release package reads.
// Planted failure: one of the two moved without the other.
func TestTheBundlePathIsTheReleasesOwn(t *testing.T) {
	t.Parallel()
	if coreapi.BundlePath != release.BundlePath {
		t.Errorf("coreapi.BundlePath = %q, release.BundlePath = %q; want one path", coreapi.BundlePath, release.BundlePath)
	}
}
