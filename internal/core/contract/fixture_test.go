package contract

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
)

// fixtureDir is the fixture's hand-authored documents (contract/fixture),
// read here as files: the contract's goldens.
const fixtureDir = "../../../contract/fixture"

// fixtureDocs is each fixture document by file name and its kind.
func fixtureDocs() map[string]Kind {
	return map[string]Kind{
		"changelog.json":          Changelog,
		"plan.json":               Plan,
		"sarif.json":              SARIF,
		"proposal.json":           Proposal,
		"grid.json":               Grid,
		"rendering-manifest.json": RenderingManifest,
		"holds.json":              Holds,
	}
}

func fixtureBytes(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(path.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestEveryFixtureDocumentIsItsOwnCanonicalBytes: decoding a document into
// the model and encoding it again gives the bytes on disk (A20).
func TestEveryFixtureDocumentIsItsOwnCanonicalBytes(t *testing.T) {
	t.Parallel()
	for name := range fixtureDocs() {
		want := fixtureBytes(t, name)
		v, err := canon.Decode(want)
		if err != nil {
			t.Fatalf("%s: decode: %v", name, err)
		}
		got, err := canon.Encode(v, canon.Document)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: canon.Encode = %v, not the bytes on disk\n%s", name, err, firstDiff(got, want))
		}
	}
}

// firstDiff is the line where a and b first differ, with its neighbours.
func firstDiff(a, b []byte) string {
	la, lb := bytes.Split(a, []byte("\n")), bytes.Split(b, []byte("\n"))
	for i := range min(len(la), len(lb)) {
		if !bytes.Equal(la[i], lb[i]) {
			return "line " + itoa(i+1) + ":\n got  " + string(la[i]) + "\n want " + string(lb[i])
		}
	}
	return "lengths " + itoa(len(la)) + " and " + itoa(len(lb))
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// schemaProps is every property name the schemas of v1 declare, found by
// walking each schema as a schema: through properties, items, the any/all/one
// lists, additionalProperties and $defs, never through a field that is itself
// named "properties".
func schemaProps(t testing.TB) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	var walk func(file string, v any)
	walk = func(file string, v any) {
		node, ok := v.(map[string]any)
		if !ok {
			return
		}
		if props, ok := node["properties"].(map[string]any); ok {
			for k, c := range props {
				if !slices.Contains(out[k], file) {
					out[k] = append(out[k], file)
				}
				walk(file, c)
			}
		}
		for _, key := range []string{"items", "additionalProperties"} {
			walk(file, node[key])
		}
		for _, key := range []string{"anyOf", "allOf", "oneOf"} {
			if list, ok := node[key].([]any); ok {
				for _, c := range list {
					walk(file, c)
				}
			}
		}
		if defs, ok := node["$defs"].(map[string]any); ok {
			for _, c := range defs {
				walk(file, c)
			}
		}
	}
	files := schemaFiles(t)
	held := heldByADocument(t, files)
	for p, body := range files {
		if !held[path.Base(p)] {
			continue
		}
		var v any
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		walk(path.Base(p), v)
	}
	return out
}

// heldByADocument is the schema files a document can carry: each that is no
// entity's, and every file one of them reaches by a $ref.
func heldByADocument(t testing.TB, files map[string]string) map[string]bool {
	t.Helper()
	bodies := map[string]string{}
	for p, body := range files {
		bodies[path.Base(p)] = body
	}
	held := map[string]bool{}
	var take func(name string)
	take = func(name string) {
		if held[name] || bodies[name] == "" {
			return
		}
		held[name] = true
		for _, part := range strings.Split(bodies[name], `"$ref": "`)[1:] {
			to, _, _ := strings.Cut(part, `"`)
			to, _, _ = strings.Cut(to, "#")
			take(path.Base(to))
		}
	}
	for name := range bodies {
		if !strings.HasPrefix(name, "entity-") {
			take(name)
		}
	}
	return held
}

// keysOf adds every object key of v to into.
func keysOf(v canon.Value, into map[string]bool) {
	switch x := v.(type) {
	case canon.Object:
		for k, c := range x {
			into[k] = true
			keysOf(c, into)
		}
	case canon.Array:
		for _, c := range x {
			keysOf(c, into)
		}
	}
}

// notInTheFixture is the fields of the schemas that no fixture document
// carries, each with why; the README says the same. A field leaves this list
// when a document carries it. A name many documents could give is excused for
// one document, as "<schema file>:<field>", so a later field of that name is
// not excused with it.
func notInTheFixture() map[string]string {
	return map[string]string{
		"since":                                "no shape of v1.0 is deprecated, so no document carries a deprecation",
		"removed_in":                           "no shape of v1.0 is deprecated, so no document carries a deprecation",
		"preset":                               "the flattened upstream set is a rulebook data file read by coverage, not a contract document; upstream_test.go holds its example",
		"sets":                                 "the flattened upstream set is a rulebook data file read by coverage, not a contract document; upstream_test.go holds its example",
		"observed":                             "the flattened upstream set is a rulebook data file read by coverage, not a contract document; upstream_test.go holds its example",
		"settings":                             "contract 2.1's schema is ahead of its writer: the commit that writes it puts it in the fixture",
		"size_guard_tokens":                    "contract 2.1's schema is ahead of its writer: the commit that writes it puts it in the fixture",
		"copy_threshold_rows":                  "contract 2.1's schema is ahead of its writer: the commit that writes it puts it in the fixture",
		"agents_max_file_bytes":                "contract 2.1's schema is ahead of its writer: the commit that writes it puts it in the fixture",
		"review_max_file_bytes":                "contract 2.1's schema is ahead of its writer: the commit that writes it puts it in the fixture",
		"no_pair":                              "contract 2.1's schema is ahead of its writer: the commit that writes it puts it in the fixture",
		"pair_path_bad":                        "contract 2.1's schema is ahead of its writer: the commit that writes it puts it in the fixture",
		"kits":                                 "only the bundle document carried it, which the contract no longer has",
		"kit":                                  "only the bundle document carried it, which the contract no longer has",
		"plugins":                              "only the bundle document carried it, which the contract no longer has",
		"adapters":                             "only the bundle document carried it, which the contract no longer has",
		"adapter":                              "only the bundle document carried it, which the contract no longer has",
		"by_reference":                         "only the bundle document carried it, which the contract no longer has",
		"tests_present":                        "only the bundle document carried it, which the contract no longer has",
		"entity-tested-set.schema.json:plugin": "only the bundle document carried it, which the contract no longer has",
		"entity-checker-code.schema.json:publisher": "only the bundle document carried it, which the contract no longer has",
		"common.schema.json:engine":                 "only the bundle document carried it, which the contract no longer has",
		"entity-release.schema.json:withdrawn":      "no release in the fixture is withdrawn",
	}
}

// TestEveryFieldOfTheSchemasIsInAFixtureDocument: the fixture is the one
// example of every field, so a field no document carries is named here with
// its reason, and a field named here that a document carries is stale.
func TestEveryFieldOfTheSchemasIsInAFixtureDocument(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for name := range fixtureDocs() {
		v, err := canon.Decode(fixtureBytes(t, name))
		if err != nil {
			t.Fatal(err)
		}
		keysOf(v, seen)
	}
	skip := notInTheFixture()
	for field, files := range schemaProps(t) {
		why, listed := skip[field]
		if !listed {
			listed = true
			for _, file := range files {
				var here bool
				why, here = skip[file+":"+field]
				listed = listed && here
			}
		}
		file := strings.Join(files, ", ")
		switch {
		case !seen[field] && !listed:
			t.Errorf("%s declares %q and no fixture document carries it", file, field)
		case seen[field] && listed:
			t.Errorf("%q is listed as absent (%s) and a fixture document carries it", field, why)
		}
	}
}
