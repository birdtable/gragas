package jsonschema_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// The schemas of the project's files beside the pin, held to the goldens
// internal/core/project reads, so the Go reader and the schema a team's
// editor uses agree on a file with nothing wrong, and each refuses what the
// reader refuses that a schema can say.

// projectGoldens is where internal/core/project keeps its goldens.
const projectGoldens = "../../core/project/testdata"

// goldenJSON is one of those goldens as JSON.
func goldenJSON(t *testing.T, kind, name string) string {
	t.Helper()
	return yamlJSON(t, filepath.Join(projectGoldens, kind, name))
}

// lockDigest is the digest the lock goldens hold throughout.
const lockDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// lockGolden is the lock golden of that name, which is JSON and read as it is.
func lockGolden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(projectGoldens, "lock", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// yamlJSON is the YAML file at path as JSON.
func yamlJSON(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ordered.ParseStrict(data)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(ordered.Plain(doc))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestProjectFileSchemasTakeTheGoldens(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	for _, kind := range []string{"lock", "state", "manifest", "waivers", "baselines"} {
		for _, name := range []string{"full.yaml", "least.yaml"} {
			doc := ""
			if kind == "lock" {
				doc = lockGolden(t, strings.TrimSuffix(name, ".yaml")+".json")
			} else {
				doc = goldenJSON(t, kind, name)
			}
			if probs, err := s.Check("v1/"+kind+".schema.json", []byte(doc)); err != nil || len(probs) != 0 {
				t.Errorf("the %s schema refuses its golden %s: %v, %v", kind, name, probs, err)
			}
		}
	}
}

// TestTheStateSchemaTakesAKeptArchive: a source's list keeps the archive it
// named, its successor and day, as the Go reader reads it and the writer
// writes it. Planted failure: the key left out of the schema, so an editor
// marks a file gragas wrote.
func TestTheStateSchemaTakesAKeptArchive(t *testing.T) {
	t.Parallel()
	doc := `{"format": 2, "withdrawn": [{"source": "a", "read": "2026-12-01", "archived": {"successor": "https://example.com/next.git", "date": "2026-11-10"}}]}`
	if probs, err := projectSchema(t).Check("v1/state.schema.json", []byte(doc)); err != nil || len(probs) != 0 {
		t.Errorf("the state schema refuses a list that keeps its archive: %v, %v", probs, err)
	}
}

// TestProjectFileSchemasTakeTheFixtureProjects: the conformance suite's
// projects hold each file in the form its schema takes.
func TestProjectFileSchemasTakeTheFixtureProjects(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	files := map[string]string{
		".gragas/pin.json": "pin", ".gragas/lock.json": "lock", ".gragas/state.yaml": "state",
		".gragas/waivers.yaml": "waivers", ".gragas/baselines.yaml": "baselines",
		"packages/api/.gragas/manifest.yaml": "manifest", "packages/web/.gragas/manifest.yaml": "manifest",
	}
	for _, p := range []string{"clean", "weakened"} {
		for file, kind := range files {
			doc := yamlJSON(t, filepath.Join("..", "assets", "fixture", "projects", p, file))
			if probs, err := s.Check("v1/"+kind+".schema.json", []byte(doc)); err != nil || len(probs) != 0 {
				t.Errorf("the %s schema refuses %s/%s: %v, %v", kind, p, file, probs, err)
			}
		}
	}
}

func TestProjectFileSchemasRefuse(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	waiver := `{"id": "w-1", "rule": "r", "path": "a.go", "reason": "Why.", "kind": "legacy", "owner": "o", "expiry": "2027-01-01", "created": {"who": "o", "when": "2026-01-01"}, "state": "active"}`
	baseline := `{"id": "b-1", "rule": "r", "tool": "eslint", "count": 3, "owner": "o", "zero_by": "2027-01-01", "created": {"who": "o", "when": "2026-01-01"}, "last_counted": {"who": "ci", "when": "2026-02-01"}}`
	for _, c := range []struct{ kind, why, doc string }{
		{"lock", "an engine", `{"engine":"1.0.0",` + strings.TrimPrefix(lockGolden(t, "least.json"), "{")},
		{"lock", "a bundle digest", `{"bundle_digest":"` + lockDigest + `",` + strings.TrimPrefix(lockGolden(t, "least.json"), "{")},
		{"lock", "no plugins", strings.Replace(lockGolden(t, "least.json"), `,"plugins":[]`, "", 1)},
		{"lock", "a file outside", strings.Replace(lockGolden(t, "full.json"), `"language/go/rules/errors.yaml"`, `"../errors.yaml"`, 1)},
		{"lock", "a digest that is not one", strings.Replace(lockGolden(t, "full.json"), lockDigest, "sha256:0", 1)},
		{"state", "an unknown key", `{"format": 1, "colour": "blue"}`},
		{"state", "a bad date", `{"format": 1, "last_fetch": "2026-13-01"}`},
		{"state", "format 1's last fetch in format 2", `{"format": 2, "last_fetch": "2026-12-01"}`},
		{"state", "an archive with no successor", `{"format": 2, "withdrawn": [{"source": "a", "read": "2026-12-01", "archived": {"date": "2026-11-10"}}]}`},
		{"state", "an archive with no date", `{"format": 2, "withdrawn": [{"source": "a", "read": "2026-12-01", "archived": {"successor": "s"}}]}`},
		{"state", "an unknown key in an archive", `{"format": 2, "withdrawn": [{"source": "a", "read": "2026-12-01", "archived": {"successor": "s", "date": "2026-11-10", "why": "w"}}]}`},
		{"manifest", "no parts", `{"format": 1, "kinds": ["service"]}`},
		{"manifest", "a part twice", `{"format": 1, "parts": ["base", "base"]}`},
		{"waivers", "an unknown key", `{"format": 1, "waivers": [` + strings.Replace(waiver, `"id"`, `"severity": "low", "id"`, 1) + `]}`},
		{"waivers", "no owner", `{"format": 1, "waivers": [` + strings.Replace(waiver, `"owner": "o", `, "", 1) + `]}`},
		{"waivers", "a bad date", `{"format": 1, "waivers": [` + strings.Replace(waiver, `2027-01-01`, `soon`, 1) + `]}`},
		{"waivers", "a closed waiver with no closing", `{"format": 1, "waivers": [` + strings.Replace(waiver, `"active"`, `"closed"`, 1) + `]}`},
		{"waivers", "an active waiver with a closing", `{"format": 1, "waivers": [` + strings.Replace(waiver, `"state": "active"`, `"state": "active", "closed": {"who": "o", "when": "2026-02-01", "why": "by-hand"}`, 1) + `]}`},
		{"baselines", "no owner", `{"format": 1, "baselines": [` + strings.Replace(baseline, `"owner": "o", `, "", 1) + `]}`},
		{"baselines", "a negative count", `{"format": 1, "baselines": [` + strings.Replace(baseline, `"count": 3`, `"count": -1`, 1) + `]}`},
		{"baselines", "a bad zero-by", `{"format": 1, "baselines": [` + strings.Replace(baseline, `"2027-01-01"`, `"2027-1-1"`, 1) + `]}`},
	} {
		if probs, err := s.Check("v1/"+c.kind+".schema.json", []byte(c.doc)); err != nil || len(probs) == 0 {
			t.Errorf("the %s schema takes a file with %s: %s (%v)", c.kind, c.why, c.doc, err)
		}
	}
}

// TestTheReportNamesNoProject: the report a project writes and may hand on
// names no project, where it is, whose it is or who wrote it (S48): its
// schema has no key for any of them, at any depth. A rendering's path is the
// file's place inside the project, as the lock holds it, and names no project.
func TestTheReportNamesNoProject(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "assets", "contract", "schema", "v2", "document-report.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	refused := []string{"project", "root", "remote", "url", "origin", "host", "author", "user", "email", "committer", "owner"}
	var walk func(v any, at string)
	walk = func(v any, at string) {
		switch v := v.(type) {
		case map[string]any:
			if props, ok := v["properties"].(map[string]any); ok {
				for k := range props {
					for _, r := range refused {
						if strings.Contains(strings.ToLower(k), r) {
							t.Errorf("the report has the key %s at %s: it names no project, place, remote or author", k, at)
						}
					}
				}
			}
			for k, x := range v {
				walk(x, at+"/"+k)
			}
		case []any:
			for _, x := range v {
				walk(x, at)
			}
		}
	}
	walk(doc, "")
}
