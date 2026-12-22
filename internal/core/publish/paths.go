package publish

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// docsPath is the path of the page of id in the folder dir.
func docsPath(dir, id string) (string, error) {
	if id == "" {
		return "", fmt.Errorf("a page of %s has no id", dir)
	}
	return dir + "/" + pageName(id) + ".md", nil
}

// pageName is the name of the page of id, for its file and for its URL, without
// the ".md". Two ids never give
// one name, also where the file system ignores case, and no name leads out of
// its folder: lower-case letters, digits, "-" and an inner "." stand for
// themselves, ":" is "~", and every other byte is "_" and its two hex digits.
// A name that would begin with "_" begins "x_" before it, since a docs host
// leaves such a file out; "__" stands in no other name.
func pageName(id string) string {
	stem, _, _ := strings.Cut(id, ".")
	var b strings.Builder
	for i := range len(id) {
		c := id[i]
		plain := c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.' && i > 0 && i < len(id)-1
		switch {
		case i == 0 && windowsDevice(stem):
			fmt.Fprintf(&b, "_%02x", c)
		case plain:
			b.WriteByte(c)
		case c == ':':
			b.WriteByte('~')
		default:
			fmt.Fprintf(&b, "_%02x", c)
		}
	}
	name := b.String()
	if strings.HasPrefix(name, "_") {
		name = "x_" + name
	}
	return name
}

// windowsDevice answers whether a file of this stem names a device on one of
// the systems a page may be checked out on.
func windowsDevice(stem string) bool {
	if slices.Contains([]string{"con", "prn", "aux", "nul"}, stem) {
		return true
	}
	number, ok := strings.CutPrefix(stem, "com")
	if !ok {
		number, ok = strings.CutPrefix(stem, "lpt")
	}
	return ok && len(number) == 1 && number[0] >= '0' && number[0] <= '9'
}

// pagePath is the form docsPath gives a page of a folder an export makes. No
// part of it begins with ".".
var pagePath = regexp.MustCompile(`^(?:rules|tags|decisions|sources|terms|guides|blocks|handbook)/[a-z0-9~-][a-z0-9_.~-]*\.md$`)

// Writes answers whether an export whose navigation takes the form nav could
// have written the file at path: a page, a guide, an include, the list of
// guides, the rows or the navigation.
func Writes(nav model.DocsNav, path string) bool {
	switch path {
	case guideList, rowsFile:
		return true
	case markdownNavFile:
		return nav == model.DocsNavMarkdown
	case docusaurusFile:
		return nav == model.DocsNavDocusaurus
	}
	return pagePath.MatchString(path)
}
