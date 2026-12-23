package git

import (
	"strings"
	"testing"
)

// TestAnErrorThatCutsAWordHidesAListedName: the words an error of a tree's
// listing, of a range's end and of a source that cannot be read cut are said
// with a listed name hidden first, and as they are with no list.
// Risk: a listed name is shown in part.
func TestAnErrorThatCutsAWordHidesAListedName(t *testing.T) {
	t.Parallel()
	word := strings.Repeat("x", 72) + " zorb quux " + strings.Repeat("y", 4100)
	record := "100644 blob " + strings.Repeat("a", 40) + "       1\t" + word + "\x00"
	hide := func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") }
	for _, c := range []struct {
		say   func(string) string
		holds string
	}{{hide, "<name>"}, {nil, "zorb..."}} {
		_, tree := parseTree(c.say, []byte(record))
		_, end := fullName(c.say, word)
		// a path holding a NUL is one that no system reads
		_, source := versionsFolder(c.say, word, value{text: "a\x00"}, value{text: "v1.0.0"})
		for i, err := range []error{tree, end, source} {
			if err == nil || !strings.Contains(err.Error(), c.holds) || c.say != nil && strings.Contains(err.Error(), "zorb") {
				t.Errorf("%d: want %q, got: %v", i, c.holds, err)
			}
		}
	}
}

// TestAWrongObjectNameIsSaidWhole: an object name of either length with one
// wrong character is said whole.
// Risk: a person can't tell which object is meant.
func TestAWrongObjectNameIsSaidWhole(t *testing.T) {
	t.Parallel()
	for _, digits := range []int{40, 64} {
		name := strings.Repeat("a", digits-1) + "g"
		if _, err := parseOID(nil, name); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%d digits: want %q in: %v", digits, name, err)
		}
	}
}
