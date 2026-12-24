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
	changelog, err := os.ReadFile(path.Join(minimalDocs, "changelog.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, old, with, says string }{
		{"a field", `"rulebook": "example"`, `"rulebook": "` + login + `"`, hidden},
		{"an unknown key", `"releases": [],`, `"releases": [], "` + login + `": 1,`, hidden},
		{"a login across the cut", `"rulebook": "example"`, `"rulebook": "` + strings.Repeat("x", 160) + " " + login + `"`, hidden},
		{"a password with a comma, in two words of a list", `"rulebook": "example"`, `"rulebook": ["https://bob:made", "up@example.com"]`, "a value that is not shown is not of type"},
		{"a password with a comma, in two unknown keys", `"releases": [],`, `"releases": [], "https://bob:made": 1, "up@example.com": 1,`, "(a value that is not shown were unexpected)"},
		{"the contract field", `"contract": "3.0",`, `"contract": "` + login + `",`, hidden},
		{"an ordinary word", `"rulebook": "example"`, `"rulebook": "Not A Slug"`, "'Not A Slug'"},
	} {
		changed := bytes.Replace(changelog, []byte(c.old), []byte(c.with), 1)
		if bytes.Equal(changed, changelog) {
			t.Fatalf("%s: the plant did not change the changelog", c.name)
		}
		_, err := contract.ReadChangelog(changed, s)
		if err == nil {
			t.Errorf("%s: the changelog is read", c.name)
			continue
		}
		said := err.Error()
		if !strings.Contains(said, c.says) || strings.Contains(said, "bob") || strings.Contains(said, "made") {
			t.Errorf("%s: %s", c.name, said)
		}
	}
}
