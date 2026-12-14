package model_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAReleaseVersionIsMajorMinorPatchAndNothingMore: a release's version is
// three numbers with no sign, no "v" and no zero before a digit, read back as
// the same text; a semantic version with a prerelease or build part is no
// release, and neither is a number past 64 bits.
// Planted failure: the prerelease and build check dropped, so semver's own
// strict reading takes 1.2.3-rc.1 and 1.2.3+build.5, which both of the old
// parsers refused.
func TestAReleaseVersionIsMajorMinorPatchAndNothingMore(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"0.0.0", "1.2.3", "10.20.30", "18446744073709551615.0.0"} {
		v, err := model.ParseReleaseVersion(s)
		if err != nil || v.String() != s {
			t.Errorf("ParseReleaseVersion(%q) = %v, %v; want %s back", s, v, err, s)
		}
	}
	for _, s := range []string{
		"1.2.3-rc.1", "1.2.3+build.5", "1.2.3-rc.1+build.5",
		"", "1.2", "1.2.3.4", "v1.2.3", "01.2.3", "1.02.3", "1.2.03", "-1.2.3", "1..3", "1.2.x", " 1.2.3",
		"18446744073709551616.0.0",
	} {
		if v, err := model.ParseReleaseVersion(s); err == nil {
			t.Errorf("ParseReleaseVersion(%q) = %v; want it refused", s, v)
		}
	}
}

// TestReleaseVersionsOrderByNumber: Compare orders by major, then minor, then
// patch, each as a number, so 1.10.0 is after 1.9.0, from each rotation of the
// list, reversed.
// Planted failure: a text compare, so 1.10.0 before 1.9.0.
func TestReleaseVersionsOrderByNumber(t *testing.T) {
	t.Parallel()
	want := []string{"0.0.1", "0.1.0", "0.10.0", "1.2.3", "1.9.0", "1.10.0", "1.10.2", "1.10.10", "2.0.0", "10.0.0"}
	for i := range want {
		in := slices.Concat(want[i:], want[:i])
		slices.Reverse(in)
		vs := make([]model.ReleaseVersion, len(in))
		for i, s := range in {
			v, err := model.ParseReleaseVersion(s)
			if err != nil {
				t.Fatal(err)
			}
			vs[i] = v
		}
		slices.SortFunc(vs, model.ReleaseVersion.Compare)
		got := make([]string, len(vs))
		for i, v := range vs {
			got[i] = v.String()
		}
		if !slices.Equal(got, want) {
			t.Fatalf("sorted %v = %v; want %v", in, got, want)
		}
	}
}
