package coreapi

import (
	"bytes"
	"strings"
	"testing"
)

// TestARewriteWritesNoNumberAsAnother. Risk: validate's rewrite of a table line
// edited by hand changes a number in it and says nothing.
func TestARewriteWritesNoNumberAsAnother(t *testing.T) {
	t.Parallel()
	const name = "tags.jsonl"
	for _, c := range []struct {
		name, number string
		lost         bool
	}{
		{"past the largest number", "1e400", true},
		{"past the largest number below zero", "-1e400", true},
		{"so near zero that it reads as zero", "1e-400", true},
		{"more digits than a float holds", "0.10000000000000000001", false},
		{"a whole number past a float's", "9007199254740993", false},
		{"past the largest number inside a list", `[1,{"x":1e400}]`, true},
	} {
		line := `{"b":` + c.number + `, "a":1}` + "\n"
		data, n, err := canonicalLines(name, []byte(line))
		if c.lost {
			if err == nil || !strings.Contains(err.Error(), "line 1 of "+name) || !strings.Contains(err.Error(), `"b"`) {
				t.Errorf("%s: %v, want line 1 and member b named", c.number, err)
			}
		} else if err != nil || n != 0 || string(data) != line {
			t.Errorf("%s: %q, %d lines, %v, want the line as it stands", c.number, data, n, err)
		}
		if form, edited := lineForm(name, []byte(line)); !edited || form != nil {
			t.Errorf("%s: lineForm = %s, %v, want a finding and no form", c.number, form, edited)
		}
	}
	for _, number := range []string{"1", "1.50", "1E2", "-0", "0.1"} {
		line := `{"b":` + number + `, "a":1}` + "\n"
		if _, n, err := canonicalLines(name, []byte(line)); err != nil || n != 1 {
			t.Errorf("%s: %d lines, %v, want the line rewritten", number, n, err)
		}
	}
}

// FuzzCanonicalLines: whatever a table file holds, its rewrite keeps every line's numbers and a second rewrite
// changes nothing.
func FuzzCanonicalLines(f *testing.F) {
	f.Add([]byte(`{"b":0.10000000000000000001, "a":[1,{"x":1E2}]}` + "\n"))
	f.Add([]byte(`{"b":1.50, "a":-0}` + "\n" + `[1]` + "\n" + `{`))
	f.Add([]byte(`{"a":1e400}` + "\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		const name = "tags.jsonl"
		once, _, err := canonicalLines(name, data)
		if err != nil {
			return
		}
		twice, n, err := canonicalLines(name, once)
		if err != nil || n != 0 || !bytes.Equal(once, twice) {
			t.Fatalf("%q, then %q, %d lines, %v", once, twice, n, err)
		}
	})
}
