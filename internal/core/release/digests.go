package release

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// DigestsFile is the name of the file beside a release's bundle that lists the
// digest of each of its assets and checker code artifacts.
const DigestsFile = "digests.txt"

// DigestsHeader is the first line of digests.txt: the form's name and its
// version. A reader that does not know the version reads nothing below it.
const DigestsHeader = "gragas-digests 1"

// Asset is one file of a release, by its path in the release and its digest
// in the prefixed form.
type Asset struct {
	Path   string
	Digest string
}

// Digests is digests.txt of a release: its header, then one line per asset,
// `asset <digest> <path>`, sorted by path; one line per artifact of checker
// code that is the rulebook's own, `checker <digest> <name> <publisher>`,
// sorted by name; and one line per parent's or import's artifact, `reference
// <digest> <rulebook> <name> <publisher>`, sorted by rulebook and then name, at
// the digest its own rulebook lists and with nothing of it copied. Each digest
// names its algorithm in its prefix (sha256:). Every sort is bytewise on the
// UTF-8 bytes of the field, so the same release is the same bytes on every
// machine: the file holds no timestamp and no path of this machine. The
// content hash of the release is computed over these bytes.
//
// A line is fields joined by one space and ended by one newline, so the writer
// refuses what would make a line read two ways: a field that is empty, holds a
// newline, or has a leading or trailing space; a space in any field but a
// line's last; two assets of one path or two artifacts of one name; and a
// digest that is not one.
func Digests(assets []Asset, code []model.CheckerRecord) ([]byte, error) {
	var refused []string
	refuse := func(format string, a ...any) { refused = append(refused, fmt.Sprintf(format, a...)) }
	assets = slices.Clone(assets)
	slices.SortFunc(assets, func(a, b Asset) int { return strings.Compare(a.Path, b.Path) })
	own, refs := checkerSorted(code)
	var b strings.Builder
	b.WriteString(DigestsHeader + "\n")
	line := func(what string, fields ...string) {
		if f, err := fieldsRefused(fields); err != nil {
			refuse("%s: the field %q: %v", what, f, err)
			return
		}
		b.WriteString(strings.Join(fields, " ") + "\n")
	}
	for i, a := range assets {
		what := "the asset " + a.Path
		switch {
		case i > 0 && a.Path == assets[i-1].Path:
			refuse("%s is listed twice", what)
		case !IsDigest(a.Digest):
			refuse("%s has no digest: %q is not one", what, a.Digest)
		default:
			line(what, "asset", a.Digest, a.Path)
		}
	}
	for i, c := range own {
		what := "the checker code " + c.Name
		switch {
		case i > 0 && c.Name == own[i-1].Name:
			refuse("%s is listed twice", what)
		case !IsDigest(c.Digest):
			refuse("%s has no digest: %q is not one", what, c.Digest)
		default:
			line(what, "checker", c.Digest, c.Name, c.Publisher)
		}
	}
	for i, c := range refs {
		what := "the checker code " + c.Name + " of " + c.From
		switch {
		case i > 0 && c.From == refs[i-1].From && c.Name == refs[i-1].Name:
			refuse("%s is listed twice", what)
		case !IsDigest(c.Digest):
			refuse("%s has no digest: %q is not one", what, c.Digest)
		default:
			line(what, "reference", c.Digest, c.From, c.Name, c.Publisher)
		}
	}
	if len(refused) > 0 {
		return nil, fmt.Errorf("%s would not read one way: %s", DigestsFile, strings.Join(refused, "; "))
	}
	return []byte(b.String()), nil
}

// IsDigest says d is a digest in the prefixed form: sha256: and 64 lowercase
// hex digits.
func IsDigest(d string) bool {
	hex, ok := strings.CutPrefix(d, digest.Prefix)
	return ok && len(hex) == 64 && strings.Trim(hex, "0123456789abcdef") == ""
}

// checkerSorted is code split into the rulebook's own, by name, and the code
// declared by reference, by the rulebook it is from and then by name: the
// order digests.txt lists them in.
func checkerSorted(code []model.CheckerRecord) (own, refs []model.CheckerRecord) {
	for _, c := range code {
		if c.From == "" {
			own = append(own, c)
		} else {
			refs = append(refs, c)
		}
	}
	slices.SortFunc(own, func(a, b model.CheckerRecord) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(refs, func(a, b model.CheckerRecord) int {
		return cmp.Or(strings.Compare(a.From, b.From), strings.Compare(a.Name, b.Name))
	})
	return own, refs
}

// fieldsRefused is the first of a line's fields that would not read one way,
// with why: the last by lastField, every other by innerField.
func fieldsRefused(fields []string) (string, error) {
	for i, f := range fields {
		check := innerField
		if i == len(fields)-1 {
			check = lastField
		}
		if err := check(f); err != nil {
			return f, err
		}
	}
	return "", nil
}

// innerField is why f cannot stand before another field on a line: it is
// empty, or holds a space or a newline.
func innerField(f string) error {
	if strings.ContainsAny(f, " \n\r") {
		return fmt.Errorf("it holds a space or a newline, and only a line's last field may hold a space")
	}
	return lastField(f)
}

// lastField is why f cannot end a line: it is empty, holds a newline, or has
// a leading or trailing space.
func lastField(f string) error {
	switch {
	case f == "":
		return fmt.Errorf("it is empty")
	case strings.ContainsAny(f, "\n\r"):
		return fmt.Errorf("it holds a newline")
	case strings.TrimSpace(f) != f:
		return fmt.Errorf("it has a leading or trailing space")
	}
	return nil
}
