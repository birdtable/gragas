package bind

import (
	"reflect"
	"testing"
)

// TestOptionWordsAreNameAndValue: a value that is JSON is that value and any
// other is text; a word with no name or no =, and a name given twice, are
// refused.
func TestOptionWordsAreNameAndValue(t *testing.T) {
	t.Parallel()
	got, err := optionsOf([]string{"max=60", "word=a=b", `digits="7"`, "list=[1]"})
	want := map[string]any{"max": float64(60), "word": "a=b", "digits": "7", "list": []any{float64(1)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	for _, words := range [][]string{{"max"}, {"=1"}, {"a=1", "a=2"}} {
		if _, err := optionsOf(words); err == nil {
			t.Errorf("%v was taken", words)
		}
	}
}
