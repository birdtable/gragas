package coreapi

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
)

type manifestOnly []byte

func (m manifestOnly) Read(string) ([]byte, error) { return m, nil }

func (m manifestOnly) List(string) ([]string, error) { return nil, nil }

// FuzzExplorerCopy (tests.generated.1): whatever the explorer's manifest
// holds, reading it does not panic, and a manifest that is taken names no
// packaging and no file outside its folder.
func FuzzExplorerCopy(f *testing.F) {
	for _, s := range []string{
		"", "{}", "null", "[]", "{", `{"digest":7}`,
		`{"packagings":[{"name":"..","files":[]}]}`,
		`{"digest":"x","packagings":[{"name":"element","files":[{"path":"../out.js","digest":"y"}]}]}`,
		`{"version":"v1.2.3","digest":"sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855","packagings":[]}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := ReadExplorerCopy(manifestOnly(data))
		if err != nil {
			return
		}
		for _, p := range c.Packagings {
			if !fs.ValidPath(p.Name) || p.Name == "." || strings.Contains(p.Name, "/") {
				t.Errorf("a packaging %q is taken", p.Name)
			}
			for _, file := range p.Files {
				if !fs.ValidPath(file.Path) || file.Path == "." {
					t.Errorf("a path %q is taken", file.Path)
				}
			}
		}
	})
}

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
