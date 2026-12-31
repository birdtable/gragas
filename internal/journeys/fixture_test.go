package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// fixtureCopy is the fixture rulebook dir below internal/host/assets/fixture,
// copied into a folder of its own (tests.isolation.1), as a map of its files.
func fixtureCopy(t *testing.T, dir string) map[string]string {
	t.Helper()
	base := filepath.Join(moduleRoot(), "internal", "host", "assets", "fixture", dir)
	files := map[string]string{}
	for _, e := range repotest.ListOrNone(t, base, "") {
		if e.Dir {
			continue
		}
		b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(e.Path)))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Path] = string(b)
	}
	if len(files) == 0 {
		t.Fatalf("fixture/%s: no files", dir)
	}
	return files
}

// TestValidateOnTheFixtureRulebooksEndsDone: the built binary reads each fixture
// rulebook with the real schemas and ends done with no finding, and a copy with
// one concern file taken out ends on findings. The fixtures are the conformance
// suite, so a schema the fixture breaks is found here and in no cheaper test.
func TestValidateOnTheFixtureRulebooksEndsDone(t *testing.T) {
	t.Parallel()
	type doc struct {
		Word     string            `json:"word"`
		Rules    int               `json:"rules"`
		Total    int               `json:"total"`
		Findings []json.RawMessage `json:"findings"`
	}
	for dir, rules := range map[string]int{"base": 15, "other": 3} {
		r := validateRun(t, rulebookFrom(t, fixtureCopy(t, dir)), "80", "--json")
		var d doc
		if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
			t.Fatalf("fixture/%s: %v\n%s%s", dir, err, r.stdout, r.stderr)
		}
		if r.code != 0 || d.Word != "done" || d.Total != 0 || d.Rules != rules {
			t.Errorf("fixture/%s: exit %d, word %q, %d rules, %d findings; want done, %d rules, none\n%s", dir, r.code, d.Word, d.Rules, d.Total, rules, r.stdout)
		}
	}
	plant := fixtureCopy(t, "base")
	delete(plant, "language/web/rules/forms.jsonl")
	r := validateRun(t, rulebookFrom(t, plant), "80", "--json")
	var d doc
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil || r.code != 1 || d.Word != "findings" || d.Total == 0 {
		t.Errorf("a base fixture without a concern file: exit %d, %q, %d findings, %v; want findings", r.code, d.Word, d.Total, err)
	}
}

// rulebookFrom is a folder holding exactly files.
func rulebookFrom(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := testenv.TempDir(t)
	put(t, dir, files)
	return dir
}
