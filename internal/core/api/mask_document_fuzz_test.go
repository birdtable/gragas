package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

// FuzzMaskDocument (tests.generated.1): a mask that hides nothing gives the
// bytes back as they were; one that hides a word gives JSON that says it
// nowhere.
func FuzzMaskDocument(f *testing.F) {
	for _, s := range []string{`{"a":"blivet"}`, `{"blivet":["blivet",1.5e3,null]}`, "{}\n{\"x\":\"\\u0062livet\"}\n", `"a`, `[[{}]]`, `{"1e999":1e999}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if marked := withMember(data, "names_hidden", []byte("true")); json.Valid(data) && !json.Valid(marked) {
			t.Fatalf("%q: marked, it is not JSON: %q", data, marked)
		}
		none := documentMask{mask: func(s string) string { return s }}
		got, changed, err := none.hide(data)
		if err != nil {
			if json.Valid(data) {
				t.Fatalf("%q: refused: %v", data, err)
			}
			return // not JSON
		}
		if changed || !bytes.Equal(got, data) {
			t.Fatalf("%q: %q, changed %v", data, got, changed)
		}
		hides := documentMask{mask: func(s string) string { return strings.ReplaceAll(s, "blivet", "-") }}
		got, _, err = hides.hide(data)
		if err != nil {
			t.Fatalf("%q: %q, %v", data, got, err)
		}
		dec := json.NewDecoder(bytes.NewReader(got))
		dec.UseNumber() // a number of JSON may be past float64
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				t.Fatalf("%q: %q is not JSON: %v", data, got, err)
			}
			if s, ok := tok.(string); ok && strings.Contains(s, "blivet") {
				t.Fatalf("%q: the word is said: %q", data, got)
			}
		}
	})
}
