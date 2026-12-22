package coreapi

import (
	"io/fs"
	"strings"
	"testing"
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
