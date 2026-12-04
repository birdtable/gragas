package model

// The one reading of a tool version range and the one order of versions: an
// adapter's tool range, which core/link reads, and a plugin grant's versions,
// which host's step runner holds a program to, are both this grammar, so the
// two are read here and nowhere else.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

// The grammar of a tool version range is closed and small: one comparator,
// or a lower bound and an upper bound joined by one space, each an operator
// (>=, >, <=, <, =) and a version major.minor.patch. Every comparator holds.
// There is no "or", no wildcard, no caret or tilde and no pre-release: a range
// a person cannot read at a glance is refused.

// ErrRange is a tool version range that does not parse or holds no version.
var ErrRange = errors.New("not a version range")

// plainVersion is a version major.minor.patch, with no zero before a digit.
var plainVersion = regexp.MustCompile(`^(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)$`)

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
			if !plainVersion.MatchString(v) {
				return "", "", fmt.Errorf("%w: %q is no version major.minor.patch", ErrRange, v)
			}
			return o, v, nil
		}
	}
	return "", "", fmt.Errorf("%w: %q starts with none of >=, >, <=, <, =", ErrRange, p)
}

// holdsAny is whether a range with both bounds holds a version.
func holdsAny(vr VersionRange) bool {
	c := CompareVersions(vr.Lower.Version, vr.Upper.Version)
	return c < 0 || c == 0 && vr.Lower.Included && vr.Upper.Included
}

// InRange is whether version, major.minor.patch, is in vr. A version of
// another form is an error matching ErrRange.
func InRange(vr VersionRange, version string) (bool, error) {
	if !plainVersion.MatchString(version) {
		return false, fmt.Errorf("%w: %q is no version major.minor.patch", ErrRange, version)
	}
	if b := vr.Lower; b.Version != "" {
		if c := CompareVersions(version, b.Version); c < 0 || c == 0 && !b.Included {
			return false, nil
		}
	}
	if b := vr.Upper; b.Version != "" {
		if c := CompareVersions(version, b.Version); c > 0 || c == 0 && !b.Included {
			return false, nil
		}
	}
	return true, nil
}

// CompareVersions orders two versions of the form major.minor.patch: -1, 0 or
// 1, each part as a number, so 1.10.0 comes after 1.9.0. The order is
// semver's, golang.org/x/mod/semver's.
func CompareVersions(a, b string) int {
	return semver.Compare("v"+a, "v"+b)
}

// VersionOrdered is whether CompareVersions orders v: a semver version, so no
// part has a leading zero. One that is not ranks below every version that is
// and ties with every other one that is not, so an order taken over it is no
// order: 02.0.0 would rank below 1.0.0.
func VersionOrdered(v string) bool {
	return semver.IsValid("v" + v)
}

// VersionWhole is whether v is a semver version written whole, as
// major.minor.patch with any prerelease and no build: what semver's
// shorthand 1.0 or 1 is not, so one release has one spelling.
func VersionWhole(v string) bool {
	return VersionOrdered(v) && semver.Canonical("v"+v) == "v"+v
}

// EngineRelease is the release a build's version names, as a tested set's
// minimum engine holds it: major.minor.patch, without the v, the prerelease
// or the build. An untagged build, v0.0.0-…, is 0.0.0, and so is a version
// that is not a semver: it claims no engine newer than any.
func EngineRelease(version string) string {
	c := semver.Canonical(version)
	if c == "" {
		return "0.0.0"
	}
	return strings.TrimPrefix(strings.TrimSuffix(c, semver.Prerelease(c)), "v")
}
