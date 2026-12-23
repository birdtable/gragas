package model

// The one reading of a tool version range and the one order of versions: an
// adapter's tool range, which core/link reads, and a plugin grant's versions,
// which host's step runner holds a program to, are both this grammar, so the
// two are read here and nowhere else.

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Masterminds/semver/v3"
	xsemver "golang.org/x/mod/semver"
)

// The grammar of a tool version range is closed and small: one comparator,
// or a lower bound and an upper bound joined by one space, each an operator
// (>=, >, <=, <, =) and a version major.minor.patch. Every comparator holds.
// There is no "or", no wildcard, no caret or tilde and no pre-release: a range
// a person cannot read at a glance is refused.

// ErrRange is a tool version range that does not parse or holds no version.
var ErrRange = errors.New("not a version range")

// ParseRange parses a tool version range. An error matches ErrRange and says
// why.
func ParseRange(s string) (VersionRange, error) {
	var vr VersionRange
	parts := strings.Split(s, " ")
	if s == "" || len(parts) > 2 {
		return vr, fmt.Errorf("%w: write one comparator, or a lower and an upper bound joined by one space", ErrRange)
	}
	var lower, upper, exact bool
	for _, p := range parts {
		op, v, err := comparator(p)
		if err != nil {
			return VersionRange{}, err
		}
		switch op {
		case "=":
			exact = true
			vr.Lower = VersionBound{Version: v, Included: true}
			vr.Upper = VersionBound{Version: v, Included: true}
		case ">=", ">":
			if lower {
				return VersionRange{}, fmt.Errorf("%w: two lower bounds", ErrRange)
			}
			lower = true
			vr.Lower = VersionBound{Version: v, Included: op == ">="}
		default:
			if upper {
				return VersionRange{}, fmt.Errorf("%w: two upper bounds", ErrRange)
			}
			upper = true
			vr.Upper = VersionBound{Version: v, Included: op == "<="}
		}
	}
	if exact && len(parts) > 1 {
		return VersionRange{}, fmt.Errorf("%w: = stands alone", ErrRange)
	}
	if lower && upper && !holdsAny(vr) {
		return VersionRange{}, fmt.Errorf("%w: no version is both %s and %s", ErrRange, parts[0], parts[1])
	}
	return vr, nil
}

// comparator splits one comparator into its operator and version.
func comparator(p string) (op, version string, err error) {
	for _, o := range []string{">=", "<=", ">", "<", "="} {
		if v, ok := strings.CutPrefix(p, o); ok {
			if err := checkBound(v); err != nil {
				return "", "", err
			}
			return o, v, nil
		}
	}
	return "", "", fmt.Errorf("%w: %q starts with none of >=, >, <=, <, =", ErrRange, p)
}

// checkBound refuses a bound that is no release's version. A number past a
// uint64 is named as too large, since the form is right.
func checkBound(v string) error {
	_, err := ParseReleaseVersion(v)
	switch {
	case errors.Is(err, strconv.ErrRange):
		return fmt.Errorf("%w: the bound %q is too large: each number is at most %d", ErrRange, v, uint64(math.MaxUint64))
	case err != nil:
		return fmt.Errorf("%w: %q is no version major.minor.patch", ErrRange, v)
	}
	return nil
}

// holdsAny is whether a range with both bounds holds a version.
func holdsAny(vr VersionRange) bool {
	c := CompareVersions(vr.Lower.Version, vr.Upper.Version)
	return c < 0 || c == 0 && vr.Lower.Included && vr.Upper.Included
}

// InRange is whether version, major.minor.patch, is in vr. It asks semver's
// constraints, one a bound. A version of another form, or a bound of one, is
// an error matching ErrRange.
func InRange(vr VersionRange, version string) (bool, error) {
	v, err := semver.StrictNewVersion(version)
	if _, plain := ParseReleaseVersion(version); err != nil || plain != nil {
		return false, fmt.Errorf("%w: %q is no version major.minor.patch", ErrRange, version)
	}
	for _, b := range []struct {
		VersionBound
		closed, open string
	}{{vr.Lower, ">=", ">"}, {vr.Upper, "<=", "<"}} {
		if b.Version == "" {
			continue
		}
		// a constraint takes more forms than a bound has, such as 1.x
		if err := checkBound(b.Version); err != nil {
			return false, err
		}
		op := b.open
		if b.Included {
			op = b.closed
		}
		c, err := semver.NewConstraint(op + b.Version)
		if err != nil {
			return false, fmt.Errorf("%w: the bound %s%s: %w", ErrRange, op, b.Version, err)
		}
		if !c.Check(v) {
			return false, nil
		}
	}
	return true, nil
}

// CompareVersions orders two versions of the form major.minor.patch: -1, 0 or
// 1, each part as a number, so 1.10.0 comes after 1.9.0. The order is
// semver's, golang.org/x/mod/semver's.
func CompareVersions(a, b string) int {
	return xsemver.Compare("v"+a, "v"+b)
}

// VersionOrdered is whether CompareVersions orders v: a semver version, so no
// part has a leading zero. One that is not ranks below every version that is
// and ties with every other one that is not, so an order taken over it is no
// order: 02.0.0 would rank below 1.0.0.
func VersionOrdered(v string) bool {
	return xsemver.IsValid("v" + v)
}

// VersionWhole is whether v is a semver version written whole, as
// major.minor.patch with any prerelease and no build: what semver's
// shorthand 1.0 or 1 is not, so one release has one spelling.
func VersionWhole(v string) bool {
	return VersionOrdered(v) && xsemver.Canonical("v"+v) == "v"+v
}

// EngineRelease is the release a build's version names, as a tested set's
// minimum engine holds it: major.minor.patch, without the v, the prerelease
// or the build. An untagged build, v0.0.0-…, is 0.0.0, and so is a version
// that is not a semver: it claims no engine newer than any.
func EngineRelease(version string) string {
	c := xsemver.Canonical(version)
	if c == "" {
		return "0.0.0"
	}
	return strings.TrimPrefix(strings.TrimSuffix(c, xsemver.Prerelease(c)), "v")
}
