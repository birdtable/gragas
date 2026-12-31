package coreapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// FuzzTableSaysPublic (tests.generated.1): whatever a rulebook.json holds, one
// that says private, and one that is not JSON, is never taken for public.
func FuzzTableSaysPublic(f *testing.F) {
	for _, s := range []string{"", "{", "null", "[]", "{}", `{"private":true}`, `{"private":false}`, `{"private":"yes"}`, `{"private":null}`, `{"private":true,"private":null}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if !tableSaysPublic(data) {
			return
		}
		if !json.Valid(data) {
			t.Errorf("%q is not JSON and is taken for public", data)
		}
		var row map[string]any
		if json.Unmarshal(data, &row) != nil {
			return
		}
		for key := range row {
			if key != "private" && strings.EqualFold(key, "private") {
				return // the table's schema refuses the key in another case
			}
		}
		if row["private"] == true {
			t.Errorf("%q says private and is taken for public", data)
		}
	})
}

// FuzzHeldColumn (tests.generated.1): whatever the base column of a rulebook's
// row holds, what is left of it is a base whose lines of allow show no reason.
func FuzzHeldColumn(f *testing.F) {
	for _, s := range []string{"", "{", "null", "7", "[]", "{}", `{"name":"b","allow":[{"rule":"a.b.1","reason":"a text"}]}`, `{"allow":[null]}`, `{"allow":7}`, `{"reason":"a text"}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		row := tableRow{"base": data}
		heldColumn(row, "base", func(b *model.Base) {
			if b != nil {
				heldReasons(b.Allow)
			}
		})
		left, ok := row["base"]
		if !ok {
			return
		}
		var b model.Base
		if err := json.Unmarshal(left, &b); err != nil {
			t.Fatalf("%q leaves %q, which is no base: %v", data, left, err)
		}
		for _, a := range b.Allow {
			if a.Reason != model.HeldText {
				t.Errorf("%q leaves the reason %q", data, a.Reason)
			}
		}
	})
}
