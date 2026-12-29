package ordered_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestParseJSONKeepsOrderAndLines: an object's members come in their order,
// each with its line. Risk: a file rewritten in another order, or a refusal
// that names the wrong line.
func TestParseJSONKeepsOrderAndLines(t *testing.T) {
	t.Parallel()
	v, _, err := ordered.ParseJSON([]byte("{\n \"b\": 1,\n \"a\": [true, null, 1.5, \"x\"]\n}\n"))
	m, ok := v.(*ordered.Map)
	if err != nil || !ok || !slices.Equal(m.Keys(), []string{"b", "a"}) || m.KeyLine("b") != 2 || m.KeyLine("a") != 3 {
		t.Fatalf("ParseJSON = %#v, %v", v, err)
	}
	for doc, want := range map[string]error{"{}\nx": ordered.ErrAfterValue, "{}\n{}": ordered.ErrAfterValue, "{\"a\":1,\n\"a\":2}": ordered.ErrDuplicateName} {
		if _, line, err := ordered.ParseJSON([]byte(doc)); !errors.Is(err, want) || line != 2 {
			t.Errorf("ParseJSON(%q) ends at line %d with %v, want line 2 and %v", doc, line, err, want)
		}
	}
}

// FuzzParseJSON: whatever ParseJSON reads is one valid JSON value.
func FuzzParseJSON(f *testing.F) {
	for _, seed := range []string{`{"a":[1,{"b":null}]}`, "[1.5e3]\n", `{"a":1,"a":2}`, "{} x", "{"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if line := ordered.ElementLine(data, "a", 1); line < 0 {
			t.Fatalf("ElementLine of %q = %d", data, line)
		}
		if _, _, err := ordered.ParseJSON(data); err == nil && !json.Valid(data) {
			t.Fatalf("ParseJSON read %q, which is no JSON", data)
		}
	})
}
