package model_test

import (
	"errors"
	"strings"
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

// TestARangeTakesAReleasesFormAndNoMore: a bound and a version are
// major.minor.patch, though semver's constraints take more. Risk: a bound such
// as 1.x is read by the constraint and holds versions no range names. The
// whole range is the in-test control.
func TestARangeTakesAReleasesFormAndNoMore(t *testing.T) {
	t.Parallel()
	from := func(v string) model.VersionRange {
		return model.VersionRange{Lower: model.VersionBound{Version: v, Included: true}}
	}
	if in, err := model.InRange(from("1.0.0"), "1.2.3"); err != nil || !in {
		t.Fatalf("InRange(>=1.0.0, 1.2.3) = %t, %v; want true", in, err)
	}
	for _, form := range []string{"1.x", "1.2", "v1.0.0", "1.0.0-rc.1", "1.0.0+b"} {
		if in, err := model.InRange(from(form), "1.2.3"); !errors.Is(err, model.ErrRange) {
			t.Errorf("InRange(>=%s, 1.2.3) = %t, %v; want ErrRange", form, in, err)
		}
		if in, err := model.InRange(from("1.0.0"), form); !errors.Is(err, model.ErrRange) {
			t.Errorf("InRange(>=1.0.0, %s) = %t, %v; want ErrRange", form, in, err)
		}
	}
	const past = "18446744073709551616.0.0"
	_, err := model.ParseRange("<" + past)
	if !errors.Is(err, model.ErrRange) || !strings.Contains(err.Error(), `the bound "`+past+`" is too large`) {
		t.Errorf("ParseRange(<%s) = %v; want ErrRange naming the bound as too large", past, err)
	}
}
