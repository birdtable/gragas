package coreapi

import (
	"encoding/json"
	"testing"
)

// FuzzOnceQuoted: what comes back is the value as it was, or the shorter quoted
// text it holds.
//
// Risk: a plugin's answer that panics the check, or is said as another text.
func FuzzOnceQuoted(f *testing.F) {
	for _, seed := range []string{``, `"a"`, `"\"a\""`, `"\"a"`, `["a"]`, `"`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		got := onceQuoted(value)
		if got == value {
			return
		}
		var outer, inner string
		if json.Unmarshal([]byte(value), &outer) != nil || outer != got || json.Unmarshal([]byte(got), &inner) != nil {
			t.Errorf("onceQuoted(%q) = %q", value, got)
		}
	})
}
