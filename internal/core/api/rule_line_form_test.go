package coreapi

import (
	"strings"
	"testing"
)

// TestARuleLineAsItIsWrittenIsNotEditedByHand: a line gragas writes is in its
// form, and one with a space or with two keys changed round is mended back to
// the same bytes. Risk: every rule gragas writes is a finding of check.
func TestARuleLineAsItIsWrittenIsNotEditedByHand(t *testing.T) {
	t.Parallel()
	const name = "core/go/rules/style.jsonl"
	r, err := readRuleLine([]byte(wholeLine))
	if err != nil {
		t.Fatal(err)
	}
	written, err := writeRuleLine(r)
	if err != nil {
		t.Fatal(err)
	}
	if form, edited := lineForm(name, written); edited || form != nil {
		t.Errorf("lineForm(as written) = %s, %v, want no change", form, edited)
	}
	for _, c := range []struct{ name, was, is string }{
		{"a space", `"statement":`, `"statement": `},
		{"two keys changed round", `"strength":"must","status":"retired"`, `"status":"retired","strength":"must"`},
	} {
		line := strings.Replace(string(written), c.was, c.is, 1)
		if line == string(written) {
			t.Fatalf("%s: the line holds no %s", c.name, c.was)
		}
		if form, edited := lineForm(name, []byte(line)); !edited || string(form) != string(written) {
			t.Errorf("%s: lineForm = %s, %v, want the line as written", c.name, form, edited)
		}
	}
	for _, c := range []struct{ name, was, is string }{
		{"a key twice", `"strength":"must"`, `"strength":"must","strength":"may"`},
		{"another letter case", `"statement":`, `"Statement":`},
	} {
		line := strings.Replace(string(written), c.was, c.is, 1)
		if line == string(written) {
			t.Fatalf("%s: the line holds no %s", c.name, c.was)
		}
		if form, edited := lineForm(name, []byte(line)); edited || form != nil {
			t.Errorf("%s: lineForm = %s, %v, want it left to the load", c.name, form, edited)
		}
		if data, n, err := canonicalLines(name, []byte(line)); err != nil || n != 0 || string(data) != line {
			t.Errorf("%s: the rewrite = %s, %d lines, want the line as it stands", c.name, data, n)
		}
	}
}
