package release_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

// TestAPlainPathStaysBelowItsFolder: a path that climbs, that starts at the
// root, or that holds what no clean path does is none.
//
// Risk: a path that a file chooses is followed out of its folder.
func TestAPlainPathStaysBelowItsFolder(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, at string
		want     bool
	}{
		{"a package", "node_modules/@example/rules", true},
		{"a name with dots", "a..b/.github", true},
		{"empty", "", false},
		{"the folder itself", ".", false},
		{"the folder above", "..", false},
		{"climbs out", "../rules", false},
		{"climbs within", "node_modules/../rules", false},
		{"from the root", "/rules", false},
		{"ends in a slash", "rules/", false},
		{"two slashes", "a//b", false},
		{"a backslash", backslashed(t, "path"), false},
		{"a line break", "node_modules/a\nb", false},
		{"no UTF-8", "node_modules/a\xff", false},
		{"below .git", "vendor/.Git/rules", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := release.PlainPath(c.at); got != c.want {
				t.Errorf("PlainPath(%q) = %t; want %t", c.at, got, c.want)
			}
		})
	}
}

// backslashed is the value of key in testdata/backslash.txt, where a line is a
// key, a space and the value, and two backslashes are read as one.
func backslashed(t *testing.T, key string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), "backslash.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, key+" "); ok {
			return strings.ReplaceAll(value, `\\`, `\`)
		}
	}
	t.Fatalf("testdata/backslash.txt states no %s", key)
	return ""
}
