package coreapi

import (
	"encoding/json"
	"testing"
	"testing/fstest"
	"unicode/utf8"
)

// FuzzDeclaredPackages: whatever one folder's package.json holds, the names of
// the next folder's are read, and a file that is no JSON declares nothing.
func FuzzDeclaredPackages(f *testing.F) {
	f.Add([]byte(`{"dependencies":{"a":"1"},"devDependencies":{"b":{}}}`))
	f.Add([]byte(`{"dependencies":["a"]}`))
	f.Add([]byte(`{`))
	f.Fuzz(func(t *testing.T, data []byte) {
		got := declaredPackages(fstest.MapFS{
			"one/package.json": {Data: data},
			"two/package.json": {Data: []byte(`{"devDependencies":{"eslint":"9"}}`)},
		}, []string{"one", "two"})
		if !got["eslint"] {
			t.Errorf("the second folder's names are lost: %v", got)
		}
		if !json.Valid(data) && len(got) != 1 {
			t.Errorf("a file that is no JSON declares names: %v", got)
		}
	})
}

// FuzzHoldsKey: a file is never both unread and a holder of the key, and a key
// counts at the top of the object alone.
func FuzzHoldsKey(f *testing.F) {
	f.Add([]byte(`{"eslintConfig":{}}`), "eslintConfig")
	f.Add([]byte(`{"a":{"stylelint":1}}`), "stylelint")
	f.Add([]byte(`[]`), "a")
	f.Fuzz(func(t *testing.T, data []byte, key string) {
		if held, err := holdsKey(data, key); held && (err != nil || !json.Valid(data)) {
			t.Errorf("a file that cannot be read holds %q: %v", key, err)
		}
		if !utf8.ValidString(key) || key == "outer" {
			return // JSON writes another key for it, or it is the one above
		}
		top, err := json.Marshal(map[string]int{key: 1})
		if err != nil {
			t.Fatal(err)
		}
		if held, err := holdsKey(top, key); err != nil || !held {
			t.Errorf("%q at the top of %s: held %v, %v", key, top, held, err)
		}
		if held, err := holdsKey([]byte(`{"outer":`+string(top)+`}`), key); err != nil || held {
			t.Errorf("%q below the top, of %s: held %v, %v", key, top, held, err)
		}
	})
}
