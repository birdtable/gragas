package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// noLoopsCode is the one file, index.js, of the check no-loops, and
// noLoopsDigest the digest of its folder: the sha256 of the line that gives the
// file's own sha256 and its path.
const (
	noLoopsCode   = "export default []\n"
	noLoopsDigest = "sha256:d6f9099afce03d8289e54c861fb1a2e5faefef4edc20ef1bd5f415b12742ba0b"
)

// TestAReleaseWritesTheDigestOfEachCheckItLists: the released checkers.jsonl
// holds each row with the digest of the files the release holds for it, one the
// rulebook wrote itself replaced, and a release whose table and folders disagree
// is refused with nothing written.
// Risk: a release no project can take, or one that says a digest its files do
// not have.
func TestAReleaseWritesTheDigestOfEachCheckItLists(t *testing.T) {
	t.Parallel()
	want := `"digest":"` + noLoopsDigest + `"`
	const row = `{"name":"no-loops","tool":"lint","publisher":"me","licence":"MIT","tests":"testdata"}` + "\n"
	for name, c := range map[string]struct {
		rows  string
		given bool
		says  string
	}{
		"listed and given":        {rows: row, given: true},
		"with a digest by hand":   {rows: strings.Replace(row, `}`, `,"digest":"sha256:00"}`, 1), given: true},
		"listed and not given":    {rows: row, says: "no --checkers folder is given"},
		"given and not listed":    {given: true, says: "which no row of checkers.jsonl names"},
		"a publisher of 2 words":  {rows: strings.Replace(row, `"me"`, `"oak tree"`, 1), given: true, says: "a publisher's name is"},
		"no checks in any manner": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, run := lineBook(t)
			if c.rows != "" {
				writeIn(t, dir, "checkers.jsonl", c.rows)
				checkedBy(t, dir, "no-loops")
			}
			built, out := testenv.TempDir(t), testenv.TempDir(t)
			if c.given {
				if err := os.Mkdir(filepath.Join(built, "no-loops"), 0o750); err != nil {
					t.Fatal(err)
				}
				writeIn(t, built, "no-loops/index.js", noLoopsCode)
			}
			args := []string{"release", "--releases", out, "--apply"}
			if c.given {
				args = append(args, "--checkers", built)
			}
			exit, said := run(args...)
			folders, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			if c.says != "" {
				if exit == 0 || len(folders) != 0 || !strings.Contains(said, c.says) {
					t.Errorf("gragas release: exit %d, %d folders, want it refused saying %q\n%s", exit, len(folders), c.says, said)
				}
				return
			}
			if exit != 0 || len(folders) != 1 {
				t.Fatalf("gragas release: exit %d, %d folders\n%s", exit, len(folders), said)
			}
			if c.rows == "" {
				return
			}
			got := readIn(t, filepath.Join(out, folders[0].Name()), "checkers.jsonl")
			if strings.Count(got, `"digest"`) != 1 || !strings.Contains(got, want) || !strings.Contains(got, `"publisher":"me"`) {
				t.Errorf("the released checkers.jsonl:\n%swant the row with %s", got, want)
			}
		})
	}
}

// checkedBy lets the owner me publish checker code in the rulebook at dir, and
// commits a test below the folder of each check named, as a release asks of a
// row.
func checkedBy(t *testing.T, dir string, names ...string) {
	t.Helper()
	edit(t, dir, "rulebook.json", `"checker_publishers": false`, `"checker_publishers": true`)
	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(dir, "checkers", name, "testdata"), 0o750); err != nil {
			t.Fatal(err)
		}
		writeIn(t, dir, "checkers/"+name+"/testdata/case.txt", "a case\n")
		// a release takes the check only as the checkout's folder holds it
		if err := os.MkdirAll(filepath.Join(dir, "checkers", name), 0o750); err != nil {
			t.Fatal(err)
		}
		writeIn(t, dir, "checkers/"+name+"/index.js", noLoopsCode)
	}
	configtest.MustGit(t, dir, nil, "add", "checkers")
	configtest.MustGit(t, dir, nil, "commit", "-qm", "tests")
}

// lineBook is a new rulebook my-rules with one rule in its own rule file, and
// what runs gragas in it.
func lineBook(t *testing.T) (string, func(...string) (int, string)) {
	t.Helper()
	return lineBookUnder(t, "")
}

// lineBookUnder is lineBook where the names list is the file at names, "" for
// none.
func lineBookUnder(t *testing.T, names string) (string, func(...string) (int, string)) {
	t.Helper()
	cfg := lockConfig(t)
	if names != "" {
		cfg.NamesFile = names
	}
	return lineBookOver(t, cfg)
}

// lineBookOver is lineBook over cfg, whose folders a test looks into.
func lineBookOver(t *testing.T, cfg config.Config) (string, func(...string) (int, string)) {
	t.Helper()
	// The state folder is trusted only where no other account may write.
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := testenv.TempDir(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"commit", "-qm", "start", "--allow-empty"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		return ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), args...)
	}
	if code, said := run("init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"); code != 0 {
		t.Fatalf("gragas init: exit %d\n%s", code, said)
	}
	layer := ""
	for line := range strings.Lines(readIn(t, dir, "tags.jsonl")) {
		var tag struct {
			Tag       string `json:"tag_id"`
			Dimension string `json:"dimension_id"`
		}
		if err := json.Unmarshal([]byte(line), &tag); err != nil {
			t.Fatal(err)
		}
		if tag.Dimension == "layer" {
			layer = tag.Tag
		}
	}
	rules := filepath.Join(dir, layer, "base", "rules")
	if err := os.MkdirAll(rules, 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, rules, "general.jsonl", fmt.Sprintf(`{"id":"base.general.1","statement":"Say why.","strength":"must","status":"active","origin":"authored","tags":["base","%s"]}`+"\n", layer))
	return dir, run
}

// TestACheckerRowWithNoPublisherIsRefused: a row of checkers.jsonl that names
// no publisher is not loaded. Risk: a check is declared that nobody publishes,
// and an importer cannot say whose code its tools would load.
func TestACheckerRowWithNoPublisherIsRefused(t *testing.T) {
	t.Parallel()
	const row = `{"licence":"MIT","name":"no-loops","publisher":"me","tests":"testdata","tool":"lint"}` + "\n"
	for name, c := range map[string]struct{ row, says string }{
		"with one": {row: row},
		"with none": {
			row:  strings.Replace(row, `"publisher":"me",`, "", 1),
			says: "line 1 was not loaded, since a column that needs a value has none",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, run := lineBook(t)
			writeIn(t, dir, "checkers.jsonl", c.row)
			checkedBy(t, dir, "no-loops")
			exit, said := run("validate")
			flat := strings.Join(strings.Fields(said), " ")
			if (exit == 0) != (c.says == "") || !strings.Contains(flat, c.says) {
				t.Errorf("gragas validate: exit %d, want it to say %q\n%s", exit, c.says, said)
			}
		})
	}
}
