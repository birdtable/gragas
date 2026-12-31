package main

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestAnAnchoredLineHidesAListedNameInAQuotedValue: a value with spaces that a
// command quotes back holds a listed name, and an anchored line of the list
// hides it there, on screen and under --json.
//
// Risk: a message says a listed name.
func TestAnAnchoredLineHidesAListedNameInAQuotedValue(t *testing.T) {
	t.Parallel()
	changelog, err := os.ReadFile(path.Join(minimalDocs, "changelog.json"))
	if err != nil {
		t.Fatal(err)
	}
	for line, value := range map[string]string{
		"^zorbquux$": "alpha zorbquux beta", "^zorb quux$": "alpha zorb quux beta", "^zorbquux beta$": "alpha zorbquux beta",
	} {
		cfg, dir, _, commit := tablesProject(t)
		cfg.NamesFile = filepath.Join(testenv.TempDir(t), "names")
		writeIn(t, filepath.Dir(cfg.NamesFile), "names", line+"\n")
		commit()
		doc := func(old, with string) string {
			changed := strings.Replace(string(changelog), old, with, 1)
			if changed == string(changelog) {
				t.Fatalf("the plant %q did not change the changelog", old)
			}
			return changed
		}
		for what, c := range map[string]struct {
			file, text string
			args       []string
		}{
			"a document's value": {"doc.json", doc(`"rulebook": "example"`, `"rulebook": "`+value+`"`), []string{"contract", "validate", "doc.json"}},
			"a document's key":   {"doc.json", doc(`"releases": [],`, `"releases": [], "`+value+`": 1,`), []string{"contract", "validate", "doc.json"}},
			"a rule map's value": {"rulemap/web.json", `{"toward": "` + value + `"}`, []string{"validate"}},
			"a rule map's key":   {"rulemap/web.json", `{"` + value + `": 1}`, []string{"validate"}},
			"an unknown command": {"", "", []string{value}},
			"explain":            {"", "", []string{"explain", value}},
		} {
			for _, more := range [][]string{nil, {"--json"}} {
				said := saidOverFile(t, cfg, dir, c.file, c.text, append(append([]string{}, c.args...), more...)...)
				if strings.Contains(said, "zorb") || !strings.Contains(said, "name>") && !strings.Contains(said, `name`+`\u003e`) {
					t.Errorf("%s, %s %v: want the name hidden:\n%s", line, what, more, said)
				}
			}
		}
	}
}
