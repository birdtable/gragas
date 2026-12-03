package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestEngineReleaseIsTheBuildsSemverWithoutItsV: a tagged build is its
// release, a prerelease and a build suffix are dropped, and an untagged build
// or a version that is not a semver is 0.0.0. Risk: a tested set whose
// minimum engine is the build's whole line, which its contract refuses.
func TestEngineReleaseIsTheBuildsSemverWithoutItsV(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, in, want string }{
		{"a tagged build is its release", "v1.2.3", "1.2.3"},
		{"a prerelease is dropped", "v1.2.3-rc.1", "1.2.3"},
		{"a build suffix is dropped", "v1.2.3+dirty", "1.2.3"},
		{"an untagged build is 0.0.0", "v0.0.0-20261129101500-abcdef123456", "0.0.0"},
		{"the build's whole line is not a semver", "v1.2.3 (abc1234) go1.26", "0.0.0"},
		{"a devel build is not a semver", "(devel)", "0.0.0"},
		{"no version is not a semver", "", "0.0.0"},
	} {
		if got := model.EngineRelease(c.in); got != c.want {
			t.Errorf("%s: EngineRelease(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}
