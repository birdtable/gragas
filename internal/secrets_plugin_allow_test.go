package internal

// The one allow-list of .gitleaks.toml: a pinned plugin's
// recorded response.json holds linter names as {"key":"<linter>"}, which
// gitleaks' generic-api-key reads as a key when the name is long. The
// allow-list names the one value, never a shape, and
// holds only where the rule, the file and the value are all so: that name there
// is not found, and a key of another shape in that file, a lowercase hex key
// that a linter's shape would let by, the same name in another file, and
// another rule's secret in that file are each found, named by their rule. The
// file holds that allow-list and no other, as its last block, so a second one,
// or a wider one, is a change this test names.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// theAllowList is .gitleaks.toml's one allow-list, which ends the file. The
// name is built from parts, so this file holds no match of the rule.
const theAllowList = "[[allowlists]]\n" +
	`description = "A pinned plugin's recorded linter names, read as generic API keys (gragas#2340)"` + "\n" +
	`targetRules = ["generic-api-key"]` + "\n" +
	`condition = "AND"` + "\n" +
	`regexTarget = "match"` + "\n" +
	`paths = ['''^plugins/[a-z0-9]+(?:-[a-z0-9]+)*/[0-9]+\.[0-9]+\.[0-9]+/testdata/cases/[^/]+/response\.json$''']` + "\n" +
	`regexes = ['''^key":"` + "exhaust" + "ruct_v5" + `"$''']` + "\n"

func TestTheGitleaksConfigHoldsItsOneAllowListLast(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(root, ".gitleaks.toml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if n := strings.Count(s, "[[allowlists]]"); n != 1 {
		t.Errorf(".gitleaks.toml holds %d allow-lists, want the one for recorded linter names: another is a change a reviewer reads, and this test names it", n)
	}
	if !strings.HasSuffix(s, "\n\n"+theAllowList) {
		t.Errorf(".gitleaks.toml does not end with its one allow-list as written here:\n%s", theAllowList)
	}
}

// recordedResponse is where a pinned plugin's recorded entries list lives.
const recordedResponse = "plugins/golangci-lint/1.0.1/testdata/cases/1-entries/response.json"

// otherShape is a made-up key of 32 letters and digits that begins with a
// capital, so no linter's name is ever its shape. It is fixed, not drawn
// anew for each run: gitleaks' generic-api-key lets by a value under its
// entropy floor of 3.5 bits, one with no digit (its ^[a-zA-Z_.-]+$
// allow-list) and one holding a stopword. A key drawn from 62 letters and
// digits has no digit about one run in 230, the likeliest cause of the
// plant going green on test run 47250363946. These 32 characters are all
// different, so its Shannon entropy is log2(32) = 5.0 bits, the most 32
// characters hold; it has ten digits, and none of gitleaks v8.30.1's 1476
// stopwords is in it. It is written in parts of 8, under the rule's shortest
// match, so this file holds no match of the rule.
const otherShape = "Q7mZ2xK9" + "pL4vN8bR" + "1tW6yH3j" + "F5dC0gSe"

// allowClone is a clone of a fresh base with path holding text, committed.
func allowClone(t *testing.T, path, text string) string {
	t.Helper()
	dir := filepath.Join(testenv.TempDir(t), "clone")
	wideGit(t, filepath.Dir(dir), "clone", "-q", secretsBase(t), dir)
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	put(t, dir, path, []byte(text))
	wideGit(t, dir, "add", "-A")
	wideGit(t, dir, "commit", "-q", "-m", "plant")
	return dir
}

func TestTheRecordedLinterNamesAreAllowedAndNothingElse(t *testing.T) {
	t.Parallel()
	// built from parts, so this file holds no match of the rule
	const linter = `{"key":"` + "exhaust" + "ruct_v5" + `"}` + "\n"
	t.Run("a linter's name in the recorded response", func(t *testing.T) {
		t.Parallel()
		if out, ok := runSecretsFrom(t, "", allowClone(t, recordedResponse, linter), "secrets-scan", "SCAN=tree"); !ok {
			t.Errorf("a recorded linter's name is found:\n%s", out)
		}
	})
	key := otherShape
	// every hex digit twice, from a letter: a linter's shape, and a key's entropy
	hex := strings.Repeat("a3f9c0e1"+"7b5d2846", 2)
	for _, c := range []struct{ name, path, text, rule, secret string }{
		{"a key of another shape in the recorded response", recordedResponse, `{"key":"` + key + `"}` + "\n", "generic-api-key", key},
		{"a lowercase hex key in the recorded response", recordedResponse, `{"key":"` + hex + `"}` + "\n", "generic-api-key", hex},
		{"a linter's name in another file", "fixtures/response.json", linter, "generic-api-key", ""},
		{"another rule's secret in the recorded response", recordedResponse, `{"note":"` + canaryToken() + `"}` + "\n", canaryRule, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out, ok := runSecretsFrom(t, "", allowClone(t, c.path, c.text), "secrets-scan", "SCAN=tree")
			shown := out
			if c.secret != "" {
				shown = strings.ReplaceAll(out, c.secret, "<the key>")
			}
			if ok || !strings.Contains(out, c.rule) || !strings.Contains(out, c.path) {
				t.Errorf("%s: ok %v, want red naming %s in %s:\n%s", c.name, ok, c.rule, c.path, shown)
			}
		})
	}
}
