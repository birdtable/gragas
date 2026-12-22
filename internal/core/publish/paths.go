package publish

import (
	"fmt"
	"slices"
	"strings"
)

// docsPath is the path of the page of id in the folder dir. Two ids never give
// one path, also where the file system ignores case, and no id gives a path
// outside dir: lower-case letters, digits, "-" and an inner "." stand for
// themselves, ":" is "~", and every other byte is "_" and its two hex digits.
// A name that would begin with "_" begins "x_" before it, since a docs host
// leaves such a file out; "__" stands in no other name.
func docsPath(dir, id string) (string, error) {
	if id == "" {
		return "", fmt.Errorf("a page of %s has no id", dir)
	}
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
	return dir + "/" + name + ".md", nil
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
