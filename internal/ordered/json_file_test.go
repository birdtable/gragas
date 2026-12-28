package ordered_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestParseJSONFileKeepsLinesOrderAndRepeats: a document gives its keys in their
// order, each with its line, and a key written twice with both lines. Planted
// failure: the line counted before the key is read.
func TestParseJSONFileKeepsLinesOrderAndRepeats(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseJSONFile([]byte("\n{\n  \"version\": 1,\r\n\n  \"b\": {\"x\": [1.5, true, null, \"l\\nm\"]},\n  \"a\": -2,\n  \"b\":\n    \"again\"\n}\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := v.(*ordered.Map)
	if !ok {
		t.Fatalf("ParseJSONFile gives a %T, want a *Map", v)
	}
	if got, want := m.Keys(), []string{"version", "b", "a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("keys %q, want %q", got, want)
	}
	if m.Line != 2 || m.KeyLine("version") != 3 || m.KeyLine("a") != 6 || m.KeyLine("b") != 7 {
		t.Errorf("lines: map %d, version %d, a %d, b %d; want 2, 3, 6, 7", m.Line, m.KeyLine("version"), m.KeyLine("a"), m.KeyLine("b"))
	}
	if got, want := m.Repeats(), []ordered.Repeat{{Key: "b", First: 5, Again: 7}}; !reflect.DeepEqual(got, want) {
		t.Errorf("repeats %v, want %v", got, want)
	}
	if n, _ := m.Get("a"); n != int64(-2) {
		t.Errorf("a is %v (%T), want the int64 -2", n, n)
	}

	v, err = ordered.ParseJSONFile([]byte(`[1.5, true, null, "l\nm", 1e2, []]`))
	if want := []any{1.5, true, nil, "l\nm", 100.0, []any{}}; err != nil || !reflect.DeepEqual(v, want) {
		t.Errorf("a list reads as %#v, %v; want %#v", v, err, want)
	}
}

// TestParseJSONFileTakesJSONAlone: what is no one JSON document is refused with its
// line, and no refusal holds a key or a value of the document. Planted failure:
// the parser's own text, which names the place by its keys.
func TestParseJSONFileTakesJSONAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, text string
		line       int
		says       string
	}{
		{"empty", "", 0, "is empty"},
		{"white space", " \n\t\n", 0, "is empty"},
		{"YAML", "version: 1\nsecret: hidden\n", 1, "invalid character"},
		{"YAML's document mark", "---\n{\"version\": 1}\n", 1, "invalid"},
		{"a comment", "{\n  // secret\n  \"version\": 1\n}\n", 2, "invalid character"},
		{"a comma at the end", "{\n  \"secret\": \"hidden\",\n}\n", 2, "invalid character"},
		{"single quotes", "{'version': 1}", 1, "invalid character"},
		{"cut off", "{\n  \"secret\": {\"hidden\": 1\n", 0, "ends before it is whole"},
		{"cut off in a string", "{\"secret\": \"hid", 1, "ends before it is whole"},
		{"a second document", "{\"version\": 1}\n{\"secret\": 1}\n", 2, "after the end"},
		{"text after the end", "{\"version\": 1}\nsecret\n", 2, "invalid character"},
		{"a whole number too large", "{\n\"secret\": 9223372036854775808}", 2, "out of range"},
		{"a number too large", "{\"secret\": 1.5e999}", 1, "out of range"},
		{"nesting", strings.Repeat("[", 300) + strings.Repeat("]", 300), 1, "nesting deeper than 200"},
		{"a byte order mark", "\xEF\xBB\xBF{}", 1, "byte order mark"},
		{"not UTF-8", "{\"secret\": \"\xff\"}", 0, "not valid UTF-8"},
		{"UTF-16", "\xFF\xFE{\x00}\x00", 0, "UTF-16"},
		{"half a surrogate pair", `{"secret": "\ud800"}`, 1, "invalid"},
	} {
		v, err := ordered.ParseJSONFile([]byte(c.text))
		e, ok := errors.AsType[*ordered.JSONError](err)
		if !ok || v != nil {
			t.Errorf("%s: %v, %v; want a JSONError and no value", c.name, v, err)
			continue
		}
		if !errors.Is(err, ordered.ErrJSON) || !strings.Contains(e.Detail, c.says) {
			t.Errorf("%s: %q, want it to say %q", c.name, e.Detail, c.says)
		}
		if c.line != 0 && e.Line != c.line {
			t.Errorf("%s: line %d, want %d (%s)", c.name, e.Line, c.line, e.Detail)
		}
		for _, w := range []string{"secret", "hid"} {
			if strings.Contains(err.Error(), w) {
				t.Errorf("%s: %q holds %q of the document", c.name, err, w)
			}
		}
	}
}

// FuzzParseJSONFile: any bytes give a value or an ErrJSON, and what is read is what
// encoding/json reads of the same bytes, where that takes them.
func FuzzParseJSONFile(f *testing.F) {
	for _, seed := range []string{
		"{\"version\": 1,\n\"programs\": {\"git\": \"/usr/bin/git\"}}\n",
		"{\"a\": 1, \"a\": 2}",
		"[1.5, 1e400, -0, 9223372036854775808, true, null]",
		"{\"a\": [[[",
		"\"\\ud800\"",
		"version: 1\n",
		"{} {}",
		"",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		v, err := ordered.ParseJSONFile(data)
		if err != nil {
			if !errors.Is(err, ordered.ErrJSON) {
				t.Fatalf("%v is no ErrJSON", err)
			}
			return
		}
		if !json.Valid(data) {
			t.Fatalf("%q was read, and is not JSON", data)
		}
		if out := ordered.JSON(v, -1); !json.Valid([]byte(out)) {
			t.Fatalf("JSON is not valid JSON:\n%s", out)
		}
	})
}
