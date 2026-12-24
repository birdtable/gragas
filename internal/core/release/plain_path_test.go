package release_test

import (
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
		{"a backslash", `node_modules\rules`, false},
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
