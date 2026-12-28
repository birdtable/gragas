package bind

import (
	"reflect"
	"testing"

	// takes -update, as every command package does
	_ "github.com/birdtable/gragas/internal/config/testing"
)

// TestOptionWordsAreNameAndValue: a value that is JSON is that value and any
// other is text; a word with no name or no =, a name given twice, and JSON
// that cannot be held as written are refused.
func TestOptionWordsAreNameAndValue(t *testing.T) {
	t.Parallel()
	got, err := optionsOf([]string{"max=60", "word=a=b", `digits="7"`, "list=[1]"})
	want := map[string]any{"max": float64(60), "word": "a=b", "digits": "7", "list": []any{float64(1)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	for _, text := range []string{"plain", "./a/b", "007", "99999999999999999999/x", `{"a":1,"a":2`, `{"a":1,"a":2}x`} {
		got, err := optionsOf([]string{"a=" + text})
		if err != nil || got["a"] != text {
			t.Errorf("%s: got %v, %v; want the text", text, got, err)
		}
	}
	for _, words := range [][]string{{"max"}, {"=1"}, {"a=1", "a=2"}, {`a={"k":1,"k":2}`}, {"a=9007199254740993"}, {"a=[1e999]"}} {
		if _, err := optionsOf(words); err == nil {
			t.Errorf("%v was taken", words)
		}
	}
}

// TestTheValueWordIsReadAsAnOptionsIs: JSON is that value and any other is
// text; null and JSON that cannot be held as written are refused.
func TestTheValueWordIsReadAsAnOptionsIs(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text string
		want any
	}{
		"a JSON object": {`{"pattern":"a($X)"}`, map[string]any{"pattern": "a($X)"}},
		"plain text":    {"always", "always"},
		"a number":      {"2", float64(2)},
	} {
		if got, err := valueOfWord(tc.text); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, %v; want %v", name, got, err, tc.want)
		}
	}
	for _, text := range []string{"", "  ", "null", `{"a":1,"a":2}`} {
		if _, err := valueOfWord(text); err == nil {
			t.Errorf("%s was taken", text)
		}
	}
}
