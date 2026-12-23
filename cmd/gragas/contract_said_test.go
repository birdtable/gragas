package main

import (
	"bytes"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/host/jsonschema"
)

// TestAContractFindingDoesNotSayALoginOfTheDocument: what a bundle from
// outside holds comes back in a finding of the real schema with no login,
// wherever it stands.
func TestAContractFindingDoesNotSayALoginOfTheDocument(t *testing.T) {
	t.Parallel()
	const login = "https://bob:zq@example.com/x"
	const hidden = "(not shown: it may hold a login)"
	a := assets.New()
	s := contract.Schemas{Check: jsonschema.Embedded(a, contract.SchemaDir), Files: a}
	bundle, err := os.ReadFile(path.Join(minimalDocs, "bundle.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, old, with, says string }{
		{"a field", `"name": "example",`, `"name": "` + login + `",`, hidden},
		{"an unknown key", `"released": false,`, `"released": false, "` + login + `": 1,`, hidden},
		{"a login across the cut", `"name": "example",`, `"name": "` + strings.Repeat("x", 160) + " " + login + `",`, hidden},
		{"a password with a comma, in two words of a list", `"name": "example",`, `"name": ["https://bob:made", "up@example.com"],`, "a value that is not shown is not of type"},
		{"a password with a comma, in two unknown keys", `"released": false,`, `"released": false, "https://bob:made": 1, "up@example.com": 1,`, "(a value that is not shown were unexpected)"},
		{"the contract field", `"contract": "3.0",`, `"contract": "` + login + `",`, hidden},
		{"an ordinary word", `"name": "example",`, `"name": "Not A Slug",`, "'Not A Slug'"},
	} {
		changed := bytes.Replace(bundle, []byte(c.old), []byte(c.with), 1)
		if bytes.Equal(changed, bundle) {
			t.Fatalf("%s: the plant did not change the bundle", c.name)
		}
		_, err := contract.ReadBundle(changed, s)
		if err == nil {
			t.Errorf("%s: the bundle is read", c.name)
			continue
		}
		said := err.Error()
		if !strings.Contains(said, c.says) || strings.Contains(said, "bob") || strings.Contains(said, "made") {
			t.Errorf("%s: %s", c.name, said)
		}
	}
}
