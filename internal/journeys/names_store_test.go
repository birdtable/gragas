package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestTheStoresRowsAreSaidUnderTheNamesMask: a check of the tables that finds
// rows quotes their ids, so validate's finding and a rule command's refusal
// say them with each listed name hidden.
// Risk: a row's id carries a listed name to the screen, --json or SARIF.
func TestTheStoresRowsAreSaidUnderTheNamesMask(t *testing.T) {
	t.Parallel()
	const listed = "zorbquux"
	dir := newFolder(t)
	if r := initRun(t, dir, "80", append(initFlags(), "--part", "go", "--apply")...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	// the check refuses a source cited twice with no place, and names the rule
	cite := `{"ref":"s1","backs":"statement"}`
	files := ruleFiles(t, "core", `{"id":"`+listed+`.errors.1","statement":"x","strength":"must","status":"active","origin":"authored",`+
		`"sources":[`+cite+`,`+cite+`]}`)
	files["sources.jsonl"] = `{"source_id":"s1","kind":"own-decision","title":"t","locator":"decision:d1"}` + "\n"
	put(t, dir, files)
	list := filepath.Join(testenv.TempDir(t), "names")
	if err := os.WriteFile(list, []byte(listed+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = list
	for _, args := range [][]string{
		{"validate"},
		{"validate", "--json"},
		{"validate", "--sarif"},
		{"rule", "new", "--concern", "go.errors", "--statement", "Wrap errors.", "--strength", "must"},
	} {
		r := run(t, dir, env, args...)
		said := r.stdout + r.stderr
		// a table wraps a long finding, so the words are matched across lines
		if !strings.Contains(strings.Join(strings.Fields(said), " "), "a rule cites a source once without a place") {
			t.Errorf("%v: exit %d, the store's check is not said:\n%s", args, r.code, said)
		}
		if strings.Contains(said, listed) {
			t.Errorf("%v: a listed name in a row id is said:\n%s", args, said)
		}
	}
}
