package plugintest_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugintest"
)

// TestAMessageHoldsNoPartOfACutWord: a text too long for its message ends
// between two words.
//
// Risk: a message holds a part of a word that was cut.
func TestAMessageHoldsNoPartOfACutWord(t *testing.T) {
	t.Parallel()
	first := strings.Repeat("x", 194)
	if got, want := plugintest.Clip(first+" "+strings.Repeat("y", 20)), first+"..."; got != want {
		t.Errorf("Clip = %q, want %q", got, want)
	}
}

// TestAWrongAnswerIsShownWithAListedNameHidden: the answer a failure shows says
// a listed name as <name> before it is cut, and no word of it where the names
// list cannot be read.
// Risk: a listed name is shown in part.
func TestAWrongAnswerIsShownWithAListedNameHidden(t *testing.T) {
	t.Parallel()
	hide := func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") }
	answer := []byte(`{"a":"` + strings.Repeat("x", 186) + ` zorb quux ` + strings.Repeat("y", 20) + `"}`)
	got := plugintest.Differ(hide, answer, []byte(`{}`))
	if !strings.Contains(got, "<name>") || strings.Contains(got, "zorb") {
		t.Errorf("%q", got)
	}
	const unread = "(not shown: the names list cannot be read)"
	if got := plugintest.Differ(func(string) string { return unread }, answer, []byte(`{}`)); !strings.Contains(got, unread) || strings.Contains(got, "zorb") {
		t.Errorf("a list not read: %q", got)
	}
}

// TestAnAnswerWithNoSpaceIsCutAfterAMember: an answer in canonical form is
// shown up to the last member that ends within the limit, or the last word,
// whichever keeps more.
//
// Risk: a failure shows nothing of the answer that failed.
func TestAnAnswerWithNoSpaceIsCutAfterAMember(t *testing.T) {
	t.Parallel()
	member := `{"a":"` + strings.Repeat("x", 100) + `"`
	long := strings.Repeat("y", 200)
	for name, c := range map[string]struct{ answer, want string }{
		"after a string":             {member + `,"b":"` + long + `"}`, member + "..."},
		"after an object":            {member + `,"b":{"c":"d"},"e":"` + long + `"}`, member + `,"b":{"c":"d"}...`},
		"after a list":               {member + `,"b":["c"],"e":"` + long + `"}`, member + `,"b":["c"]...`},
		"a comma inside a word":      {member + `,"b":"c,` + long + `"}`, member + "..."},
		"an escaped quote, a comma":  {member + `,"b":"c\",` + long + `"}`, member + "..."},
		"a bracket, a comma in text": {member + `,"b":"c],` + long + `"}`, member + "..."},
		"a word after the member":    {member + `,"b":"some words ` + long + `"}`, member + `,"b":"some words...`},
		"one long string":            {`{"a":"` + long + `"}`, "..."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := plugintest.Clip(c.answer); got != c.want {
				t.Errorf("Clip = %q, want %q", got, c.want)
			}
		})
	}
}
