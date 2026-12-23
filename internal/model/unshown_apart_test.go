package model_test

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// noText is the row of a text that holds nothing.
const noText = ""

// TestAnEscapeThatStandsApartJoinsNoWord: each run of characters that is
// escaped has a space on each side, a backslash is doubled, and a byte that is
// no UTF-8 is said as itself. Text with none of these is as it was.
//
// Risk: a listed name that an escape's letters are joined to is not found.
// Planted: the escape joined, the backslash single, and a bad byte dropped.
func TestAnEscapeThatStandsApartJoinsNoWord(t *testing.T) {
	t.Parallel()
	escaped, err := os.ReadFile("testdata/escape-apart.txt")
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		noText:                             "",
		"a name/b.js":                      "a name/b.js",
		"a\nname":                          `a \n name`,
		"\u202ename\x1b\x1b":               `\u202e name \x1b\x1b`,
		strings.TrimSpace(string(escaped)): `a\\nname`,
		"a\xffname":                        `a \xff name`,
		"a\ufffdname":                      "a\ufffdname",
	} {
		if got := model.ShownApart(text); got != want {
			t.Errorf("%q is said as %s, want %s", text, got, want)
		}
	}
}
