package jsonschema_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The schemas of the project's files beside the pin, held to the goldens
// internal/core/project reads, so the Go reader and the schema a team's
// editor uses agree on a file with nothing wrong, and each refuses what the
// reader refuses that a schema can say.

// projectGoldens is where internal/core/project keeps its goldens.
const projectGoldens = "../../core/project/testdata"

// lockDigest is the digest the lock goldens hold throughout.
const lockDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// goldenJSON is the golden of that kind and name, without its line break.
func goldenJSON(t *testing.T, kind, name string) string {
	t.Helper()
	return fileJSON(t, filepath.Join(projectGoldens, kind, name))
}

// fileJSON is the JSON file at path, without its line break.
func fileJSON(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

func TestProjectFileSchemasTakeTheGoldens(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	for _, kind := range []string{"lock", "state", "manifest", "waivers", "baselines"} {
		for _, name := range []string{"full.json", "least.json"} {
			if kind == "waivers" {
				name += "l"
			}
			for doc := range strings.SplitSeq(goldenJSON(t, kind, name), "\n") {
				if doc == "" {
					continue
				}
				if probs, err := s.Check("v1/"+kind+".schema.json", []byte(doc), nil); err != nil || len(probs) != 0 {
					t.Errorf("the %s schema refuses its golden %s: %v, %v", kind, name, probs, err)
				}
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
	if probs, err := projectSchema(t).Check("v1/state.schema.json", []byte(doc), nil); err != nil || len(probs) != 0 {
		t.Errorf("the state schema refuses a list that keeps its archive: %v, %v", probs, err)
	}
}

// TestProjectFileSchemasTakeTheFixtureProjects: the conformance suite's
// projects hold each file in the form its schema takes.
func TestProjectFileSchemasTakeTheFixtureProjects(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	files := map[string]string{
		".gragas/pin.json": "pin", ".gragas/lock.json": "lock", ".gragas/state.json": "state",
		".gragas/baselines.json":             "baselines",
		"packages/api/.gragas/manifest.json": "manifest", "packages/web/.gragas/manifest.json": "manifest",
	}
	for _, p := range []string{"clean", "weakened"} {
		for file, kind := range files {
			for doc := range strings.SplitSeq(fileJSON(t, filepath.Join("..", "assets", "fixture", "projects", p, file)), "\n") {
				if probs, err := s.Check("v1/"+kind+".schema.json", []byte(doc), nil); err != nil || len(probs) != 0 {
					t.Errorf("the %s schema refuses %s/%s: %v, %v", kind, p, file, probs, err)
				}
			}
		}
	}
}

func TestProjectFileSchemasRefuse(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	waiver := `{"format": 1, "id": "w-1", "rule": "r", "path": "a.go", "reason": "Why.", "kind": "legacy", "owner": "o", "expiry": "2027-01-01", "created": {"who": "o", "when": "2026-01-01"}, "state": "active"}`
	baseline := `{"id": "b-1", "rule": "r", "tool": "eslint", "count": 3, "owner": "o", "zero_by": "2027-01-01", "created": {"who": "o", "when": "2026-01-01"}, "last_counted": {"who": "ci", "when": "2026-02-01"}}`
	for _, c := range []struct{ kind, why, doc string }{
		{"lock", "an engine", `{"engine":"1.0.0",` + strings.TrimPrefix(goldenJSON(t, "lock", "least.json"), "{")},
		{"lock", "a bundle digest", `{"bundle_digest":"` + lockDigest + `",` + strings.TrimPrefix(goldenJSON(t, "lock", "least.json"), "{")},
		{"lock", "no plugins", strings.Replace(goldenJSON(t, "lock", "least.json"), `,"plugins":[]`, "", 1)},
		{"lock", "a file outside", strings.Replace(goldenJSON(t, "lock", "full.json"), `"language/go/rules/errors.yaml"`, `"../errors.yaml"`, 1)},
		{"lock", "a digest that is not one", strings.Replace(goldenJSON(t, "lock", "full.json"), lockDigest, "sha256:0", 1)},
		{"state", "an unknown key", `{"format": 2, "colour": "blue"}`},
		{"state", "format 1", `{"format": 1}`},
		{"state", "a bad date", `{"format": 2, "withdrawn": [{"source": "a", "read": "2026-13-01"}]}`},
		{"state", "a last fetch for the whole file", `{"format": 2, "last_fetch": "2026-12-01"}`},
		{"state", "an archive with no successor", `{"format": 2, "withdrawn": [{"source": "a", "read": "2026-12-01", "archived": {"date": "2026-11-10"}}]}`},
		{"state", "an archive with no date", `{"format": 2, "withdrawn": [{"source": "a", "read": "2026-12-01", "archived": {"successor": "s"}}]}`},
		{"state", "an unknown key in an archive", `{"format": 2, "withdrawn": [{"source": "a", "read": "2026-12-01", "archived": {"successor": "s", "date": "2026-11-10", "why": "w"}}]}`},
		{"manifest", "no parts", `{"format": 1, "kinds": ["service"]}`},
		{"manifest", "a part twice", `{"format": 1, "parts": ["base", "base"]}`},
		{"waivers", "an unknown key", strings.Replace(waiver, `"id"`, `"severity": "low", "id"`, 1)},
		{"waivers", "no owner", strings.Replace(waiver, `"owner": "o", `, "", 1)},
		{"waivers", "a bad date", strings.Replace(waiver, `2027-01-01`, `soon`, 1)},
		{"waivers", "a closed waiver with no closing", strings.Replace(waiver, `"active"`, `"closed"`, 1)},
		{"waivers", "an active waiver with a closing", strings.Replace(waiver, `"state": "active"`, `"state": "active", "closed": {"who": "o", "when": "2026-02-01", "why": "by-hand"}`, 1)},
		{"baselines", "no owner", `{"format": 1, "baselines": [` + strings.Replace(baseline, `"owner": "o", `, "", 1) + `]}`},
		{"baselines", "a negative count", `{"format": 1, "baselines": [` + strings.Replace(baseline, `"count": 3`, `"count": -1`, 1) + `]}`},
		{"baselines", "a bad zero-by", `{"format": 1, "baselines": [` + strings.Replace(baseline, `"2027-01-01"`, `"2027-1-1"`, 1) + `]}`},
	} {
		if probs, err := s.Check("v1/"+c.kind+".schema.json", []byte(c.doc), nil); err != nil || len(probs) == 0 {
			t.Errorf("the %s schema takes a file with %s: %s (%v)", c.kind, c.why, c.doc, err)
		}
	}
}

// TestTheHoldsFixturesFitTheirSchema: the holds files the organisation's
// queries are tried over are ones the document's schema takes.
func TestTheHoldsFixturesFitTheirSchema(t *testing.T) {
	t.Parallel()
	s := contractSchema(t)
	for _, p := range []string{"clean", "weakened"} {
		doc := fileJSON(t, filepath.Join("..", "..", "core", "link", "testdata", "organisation", p, "holds.json"))
		if probs, err := s.Check("v3/document-holds.schema.json", []byte(doc), nil); err != nil || len(probs) != 0 {
			t.Errorf("the holds schema refuses the fixture of %s: %v, %v", p, probs, err)
		}
	}
}

// TestTheReportNamesNoProject: the holds file a project writes and may hand on
// names no project, where it is, whose it is or who wrote it (S48): its
// schema has no key for any of them, at any depth. Every member is listed
// here, so a new one is red until somebody has judged what it may carry; true
// marks one that carries the project's own text.
func TestTheReportNamesNoProject(t *testing.T) {
	t.Parallel()
	var doc any
	path := filepath.Join("..", "assets", "contract", "schema", "v3", "document-holds.schema.json")
	if err := json.Unmarshal([]byte(fileJSON(t, path)), &doc); err != nil {
		t.Fatal(err)
	}
	refused := []string{"project", "root", "remote", "url", "origin", "host", "author", "user", "email", "committer", "owner"}
	members := map[string]bool{
		"contract": false, "format": false, "lock_digest": false,
		"pin": false, "pin.rulebook": false, "pin.version": false,
		"made_over": false, "made_over[].path": true, "made_over[].digest": false,
		"holds": false, "holds.held": false, "holds.half": false, "holds.reader": false,
		"holds.open": false, "holds.open[].rule": false, "holds.open[].why": false,
		"places": false, "places[].place": false, "places[].values": true,
		"left_out": false, "left_out[].rule": false, "left_out[].path": true,
		"own_unexplained": false, "suppressed": false, "suppressed[].rule": false,
		"suppressed[].count": false, "suppressed[].uncited": false,
		"unjudged": false, "unjudged[].rulebook": false, "unjudged[].as": false, "unjudged[].rules": false,
		"waivers": false, "waivers[].rule": false, "waivers[].path": true, "waivers[].until": false,
	}
	got := map[string]bool{}
	var walk func(v any, at string)
	walk = func(v any, at string) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				switch k {
				case "properties":
					props, _ := x.(map[string]any)
					for name, of := range props {
						member := strings.TrimPrefix(at+"."+name, ".")
						got[member] = true
						for _, r := range refused {
							if strings.Contains(strings.ToLower(name), r) {
								t.Errorf("the holds file has the member %s: it names no project, place, remote or author", member)
							}
						}
						walk(of, member)
					}
				case "items":
					walk(x, at+"[]")
				default:
					walk(x, at)
				}
			}
		case []any:
			for _, x := range v {
				walk(x, at)
			}
		}
	}
	walk(doc, "")
	if want, have := slices.Sorted(maps.Keys(members)), slices.Sorted(maps.Keys(got)); !slices.Equal(want, have) {
		t.Errorf("the holds file has the members %v, listed are %v", have, want)
	}
}
