package coreapi

import (
	"strings"
	"testing"
)

// TestUpgradeSaysAScopedNameWholeAndNoLogin: a word that is a name under a
// package's scope is said, alone and quoted in a sentence, and every word that
// can hold a login is hidden beside it.
//
// Risk: a typed word that is no address is not repeated, or a password or a
// token is, because it opens as a package's scope does.
func TestUpgradeSaysAScopedNameWholeAndNoLogin(t *testing.T) {
	t.Parallel()
	for _, word := range []string{"@scope/pkg", "@scope/no-such%20rule#1"} {
		// the last holds the words that stand for a login, which tell of none
		for _, text := range []string{word, `the release "` + word + `", which is not a version`, loginNotShown + " beside " + word} {
			if said := upgradeWord(nil, text); said != text {
				t.Errorf("%q is said %q, want it whole", text, said)
			}
		}
	}
	for _, text := range []string{
		"@scope/x?token=made-up",
		"@scope/x#token=made-up",
		"@scope/someone%3Amade-up%40host.example",
		"@scope/someone%253Amade-up%2540host.example",
		"@scope/x@made-up.example",
		"made-up@scope/x",
		"@scope/x%zz#made-up",
		`the release "@scope/x#1", and https://someone:made-up@host.example/r`,
		"https://someone:pass @scope/made-up#1",
		"@scope/x;--password;made-up",
		"@scope/x,--token,made-up",
		"@scope/x%3B--password%3Bmade-up",
		"@scope/x%20--password%20made-up",
		"--password @scope/made-up#1",
		"--header @scope/x-password made-up",
		"@scope/x-token :made-up",
		"@scope/x%20--password made-up",
	} {
		if said := upgradeWord(nil, text); strings.Contains(said, "made-up") {
			t.Errorf("%q is said %q", text, said)
		}
	}
}
