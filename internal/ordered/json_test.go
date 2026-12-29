package ordered_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestParseJSONReadsWhatTheStrictReaderReads: a JSON document comes out as the
// same values, keys in their order and on their lines.
// Risk: a reader moved to it sees another document, a file is rewritten in
// another order, or a refusal names the wrong line.
func TestParseJSONReadsWhatTheStrictReaderReads(t *testing.T) {
	t.Parallel()
	doc := []byte("{\n \"b\": [1, 2.5, -3, true, null, \"x\\n\"],\n \"a\": {\"c\": {}, \"d\": []}\n}\n")
	got, err := ordered.ParseJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := got.(*ordered.Map)
	if !ok || m.Line != 1 || m.KeyLine("b") != 2 || m.KeyLine("a") != 3 || !reflect.DeepEqual(m.Keys(), []string{"b", "a"}) {
		t.Fatalf("got %#v", got)
	}
	want, err := ordered.ParseStrict(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ordered.Plain(got), ordered.Plain(want)) || ordered.JSON(got, 1) != ordered.JSON(want, 1) {
		t.Fatalf("got %s\nwant %s", ordered.JSON(got, 1), ordered.JSON(want, 1))
	}
	if v, err := ordered.ParseJSON([]byte("[1e3]")); err != nil || !reflect.DeepEqual(v, []any{1000.0}) {
		t.Errorf("an exponent: got %v, %v", v, err)
	}
	if _, err := ordered.ParseJSON([]byte(strings.Repeat("[", 200) + strings.Repeat("]", 200))); err != nil {
		t.Errorf("200 levels: %v", err)
	}
	if v, err := ordered.ParseJSON([]byte("[\"a\ufeff\"]")); err != nil || !reflect.DeepEqual(v, []any{"a\ufeff"}) {
		t.Errorf("a byte order mark inside a string: got %q, %v", v, err)
	}
	for _, empty := range []string{"", " \n"} {
		if v, err := ordered.ParseJSON([]byte(empty)); v != nil || err != nil {
			t.Errorf("%q: got %v, %v", empty, v, err)
		}
	}
}

// TestParseJSONRefusesWhatIsNotJSON: what only a YAML reader takes is refused
// with its line, and no refusal calls the document YAML.
// Risk: a file named JSON is read as YAML, or its writer is sent to look for YAML.
// Planted failure: a refusal of ParseJSON with the YAML reader's first word.
func TestParseJSONRefusesWhatIsNotJSON(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		doc, want string
		kind      error
	}{
		"a YAML mapping":     {"format: 1\n", "line 1: not JSON", ordered.ErrSyntax},
		"a bare word":        {"{\"a\":\n b}", "line 2: not JSON", ordered.ErrSyntax},
		"a trailing comma":   {"{\"a\": 1,\n}", "line 2: not JSON", ordered.ErrSyntax},
		"a comment":          {"{}\n# x\n", "line 2: something follows", ordered.ErrAfterValue},
		"a second document":  {"{}\n{}", "line 2: something follows", ordered.ErrAfterValue},
		"an unended one":     {"{\"a\": [", "not JSON", ordered.ErrSyntax},
		"a key twice":        {"{\"a\": 1,\n\"a\": 2}", "line 2: the key a is written again, first at line 1", ordered.ErrDuplicateName},
		"one level too deep": {strings.Repeat("[", 201) + strings.Repeat("]", 201), "nesting deeper", ordered.ErrSyntax},
		"too deep":           {strings.Repeat("[", 20000), "nesting deeper", ordered.ErrSyntax},
		"no UTF-8 after the replacement character": {"[\"\uFFFD\",\n \"\xff\"]", "line 2: the document is not valid UTF-8", ordered.ErrSyntax},
		"no UTF-8":                                     {"{\"a\":\n \"\xff\"}", "line 2: the document is not valid UTF-8", ordered.ErrSyntax},
		"a byte order mark":                            {"\ufeff{}", "line 1: a byte order mark", ordered.ErrSyntax},
		"a byte order mark between two tokens":         {"[\n\ufeff1]", "line 2: not JSON", ordered.ErrSyntax},
		"no UTF-8 after a byte order mark in a string": {"[\"\ufeff\",\n \"\xff\"]", "line 2: the document is not valid UTF-8", ordered.ErrSyntax},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v, err := ordered.ParseJSON([]byte(tc.doc))
			bad, ok := errors.AsType[*ordered.SyntaxError](err)
			if !ok || v != nil || !strings.Contains(err.Error(), tc.want) || !errors.Is(err, tc.kind) {
				t.Fatalf("got %v, %v, want %q", v, err, tc.want)
			}
			if same := bad.ErrorSaid(func(s string) string { return s }); err.Error() != bad.Detail || same != bad.Detail {
				t.Errorf("the refusal reads %q, and %q said word by word; want %q, with no word on YAML", err, same, bad.Detail)
			}
		})
	}
}

// FuzzParseJSON: no input panics, what is read is JSON to encoding/json too,
// and each refusal is a SyntaxError.
func FuzzParseJSON(f *testing.F) {
	for _, seed := range []string{"", "{}", "[1.5e3,\"a\",null]", "{\"a\":[1,{\"b\":null}]}", "{\"a\":1,\"a\":2}", "a: 1", "[[[", "{}{}", "{", "\ufeff{}", "\"\xff\""} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if line := ordered.ElementLine(data, "a", 1); line < 0 {
			t.Fatalf("ElementLine of %q = %d", data, line)
		}
		v, err := ordered.ParseJSON(data)
		if _, ok := errors.AsType[*ordered.SyntaxError](err); err != nil && !ok {
			t.Fatalf("%q refused with %v", data, err)
		}
		if err == nil && v != nil && !json.Valid(data) {
			t.Fatalf("%q was read and is not JSON", data)
		}
	})
}
