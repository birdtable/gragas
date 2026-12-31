package main

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// The names mask over a word of a document that a schema check or a reader
// says: the word stands behind an escape, or across the cut of a message, so
// the mask of the finished text does not find it. No list is every message as
// it was. Contract validate and the grid's reader also stand for the schema
// the program hands on: over one with no mask they say the name.
// Risk: a finding about a document says a listed name, and it leaves the
// machine.
func TestNoCommandSaysAListedNameAWordOfADocumentHolds(t *testing.T) {
	t.Parallel()
	// As a JSON document writes it: a line break, then the listed name.
	escaped, err := os.ReadFile(path.Join("testdata", "escaped-line-break.txt"))
	if err != nil {
		t.Fatal(err)
	}
	behind := strings.TrimSpace(string(escaped)) + listedName
	across := strings.Repeat("x", 192) + " " + listedName
	changelog, err := os.ReadFile(path.Join(minimalDocs, "changelog.json"))
	if err != nil {
		t.Fatal(err)
	}
	grid, err := contract.EncodeGrid(model.ProofGrid{Cells: []model.Cell{{Binding: provenCell, ToolVersion: "1.0.0", Result: "pass", Rung: 3, Level: model.RunPair}}})
	if err != nil {
		t.Fatal(err)
	}
	doc := func(old, with string) string {
		changed := strings.Replace(string(changelog), old, with, 1)
		if changed == string(changelog) {
			t.Fatalf("the plant %q did not change the changelog", old)
		}
		return changed
	}
	rows := []struct {
		name, file, text, says string
		args                   []string
	}{
		{"contract validate, a key", "doc.json", doc(`"releases": [],`, `"releases": [], "`+behind+`": 1,`), "unexpected", []string{"contract", "validate", "doc.json"}},
		{"contract validate, a value across the cut", "doc.json", doc(`"rulebook": "example"`, `"rulebook": "`+across+`"`), "xxxx", []string{"contract", "validate", "doc.json"}},
		{"explain, the proof grid, a key across the cut", "proof/grid.json", strings.Replace(string(grid), "{", `{"`+strings.Repeat("x", 153)+" "+listedName+`": 1,`, 1), "xxxx", []string{"explain", "base.general.1"}},
		{"validate, a rule map across the cut", "rulemap/web.json", `{"toward": "` + across + `"}`, "xxxx", []string{"validate"}},
		{"validate, a rule map's key", "rulemap/web.json", `{"` + behind + `": 1}`, "unexpected", []string{"validate"}},
		{"coverage, an upstream list", "upstream/t.flat.json", `{"version":1,"tool":"t","sets":[],"observed":[],"` + behind + `":1}`, "upstream set is not read", []string{"coverage"}},
	}
	for _, listed := range []bool{true, false} {
		cfg, dir, _, commit := tablesProject(t)
		if listed {
			cfg.NamesFile = filepath.Join(testenv.TempDir(t), "names")
			writeIn(t, filepath.Dir(cfg.NamesFile), "names", listedName+"\n")
		}
		commit()
		for _, c := range rows {
			said := saidOverFile(t, cfg, dir, c.file, c.text, c.args...)
			switch {
			case !strings.Contains(said, c.says):
				t.Errorf("listed %v, %s: does not say %q:\n%s", listed, c.name, c.says, said)
			case listed && strings.Contains(said, "zorb"):
				t.Errorf("%s: says the name:\n%s", c.name, said)
			case !listed && !strings.Contains(c.name, "cut") && !strings.Contains(said, "zorbquux"):
				t.Errorf("no list, %s: the word is not said as it was:\n%s", c.name, said)
			}
		}
	}
}

// saidOverFile is what the command says with text at name under dir, which
// holds no such file after. With no name, no file is written.
func saidOverFile(t *testing.T, cfg config.Config, dir, name, text string, args ...string) string {
	t.Helper()
	if name == "" {
		_, _, said := loadsOf(t, cfg, dir, args...)
		return said
	}
	at := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	writeIn(t, dir, name, text)
	_, _, said := loadsOf(t, cfg, dir, args...)
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	return said
}
