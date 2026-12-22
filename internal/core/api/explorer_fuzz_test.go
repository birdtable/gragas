package coreapi

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
)

// FuzzMaskedJSON (tests.generated.1): no listed name is left in what
// maskedJSON writes, as text or behind an escape, and JSON stays JSON. The
// names are made up.
func FuzzMaskedJSON(f *testing.F) {
	names, err := format.ParseNames([]byte("quillfern\nmorrow-vale\n"))
	if err != nil {
		f.Fatal(err)
	}
	for _, s := range []string{
		"", "{", "null", "[]", "quillfern", `{"a":"Quillfern"}`, `{"quillfern":[1,"morrow-vale"]}`,
		`{"a":"\u0071uillfern"}`, `{"a":"\u0071uillfern","a":1}`, "{\"a\":1}\n{\"b\":\"quillfern\"}\n",
		`{"quillfern":1,"\u0071uillfern":2}`, `{"a":12345678901234567890}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		got, one := maskedJSON(data, names)
		if !one {
			return
		}
		if m := names.Find(string(got)); m != "" {
			t.Errorf("%q still holds %q", got, m)
		}
		if !json.Valid(data) {
			return
		}
		if !json.Valid(got) {
			t.Errorf("%q became %q, which is not JSON", data, got)
		}
		// every string as written, those of a key given twice too
		in := json.NewDecoder(bytes.NewReader(got))
		in.UseNumber()
		for {
			token, err := in.Token()
			if err != nil {
				return
			}
			if s, ok := token.(string); ok && names.Find(s) != "" {
				t.Errorf("%q holds %q behind an escape", got, s)
			}
		}
	})
}
