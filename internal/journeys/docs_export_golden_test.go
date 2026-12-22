package journeys

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest/golden"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	// exportFixture is the table rulebook the export goldens are made from, and
	// the folder of the rows and the navigation already held for it.
	exportFixture = "../../cmd/gragas/testdata/docs-export"
	// exportGoldens holds every other file of the export, the manifest among them.
	exportGoldens  = "testdata/docs-export"
	exportManifest = "rendering-manifest.json"
)

// heldBesideTheFixture names the files whose goldens stand beside the fixture,
// where the test of DocsPages reads them too: they are compared, never written.
// The navigation is not one: the command's lists the handbook, DocsPages' no chapter.
func heldBesideTheFixture() []string { return []string{"rows.json"} }

func committedExport(name string) string {
	dir := exportGoldens
	if slices.Contains(heldBesideTheFixture(), name) {
		dir = exportFixture
	}
	return filepath.Join(filepath.FromSlash(dir), filepath.FromSlash(name)+".golden")
}

// Risk: the export of one rulebook changes, a page, the navigation, the rows or
// the manifest, and no committed file shows it.
// Owner: explorer.
// Reason: the manifest is written only by the command's own write.
func TestTheDocsExportOfTheFixtureIsTheGoldens(t *testing.T) {
	t.Parallel()
	tables, err := filepath.Glob(filepath.Join(filepath.FromSlash(exportFixture), "*.jsonl"))
	if err != nil || len(tables) == 0 {
		t.Fatalf("no tables in %s: %v", exportFixture, err)
	}
	files := map[string]string{}
	for _, table := range tables {
		files[filepath.Base(table)] = read(t, "", table)
	}
	pairs, err := filepath.Glob(filepath.Join(filepath.FromSlash(exportFixture), "pairs", "*", "*", "*"))
	if err != nil || len(pairs) == 0 {
		t.Fatalf("no pairs in %s: %v", exportFixture, err)
	}
	for _, pair := range pairs {
		name, err := filepath.Rel(filepath.FromSlash(exportFixture), pair)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.ToSlash(name)] = read(t, "", pair)
	}
	dir := t.TempDir()
	put(t, dir, files)
	if r := docsRun(t, dir, "80", "--profile", "docusaurus", "--out", "pages"); r.code != 0 {
		t.Fatalf("docs: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	wrote := tree(t, filepath.Join(dir, "pages"))
	for _, name := range slices.Sorted(maps.Keys(wrote)) {
		if !slices.Contains(heldBesideTheFixture(), name) {
			golden.FileIn(t, exportGoldens, name+".golden", []byte(wrote[name]))
		} else if want := read(t, "", committedExport(name)); wrote[name] != want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, wrote[name], want)
		}
	}
	// A golden of a file the export no longer writes would still pass above.
	held := slices.Clone(heldBesideTheFixture())
	for name := range tree(t, filepath.FromSlash(exportGoldens)) {
		held = append(held, strings.TrimSuffix(name, ".golden"))
	}
	slices.Sort(held)
	if got := slices.Sorted(maps.Keys(wrote)); !slices.Equal(got, held) {
		t.Errorf("the export wrote %v, the committed files are of %v", got, held)
	}
}

// secondReader reads a docs export by its manifest and the manifest's published
// schema, with none of gragas's code, and says what does not hold. It can check
// each written_hash against its file; a source_hash is of rows no file holds, so
// only the schema judges its form.
func secondReader(t *testing.T, manifest []byte, files map[string][]byte) []string {
	t.Helper()
	compiler := jsonschema.NewCompiler()
	for _, name := range []string{"common.schema.json", "document-rendering-manifest.schema.json"} {
		doc, err := jsonschema.UnmarshalJSON(strings.NewReader(read(t, "", filepath.Join("..", "host", "assets", "contract", "schema", "v2", name))))
		if err != nil {
			t.Fatal(err)
		}
		if err := compiler.AddResource("mem:///"+name, doc); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := compiler.Compile("mem:///document-rendering-manifest.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(manifest))
	if err != nil {
		return []string{"the manifest is not JSON: " + err.Error()}
	}
	if err := schema.Validate(doc); err != nil {
		return []string{"the manifest breaks its schema: " + err.Error()}
	}
	var m struct {
		Renderings []struct {
			Path    string `json:"path"`
			Written string `json:"written_hash"`
		} `json:"renderings"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatal(err)
	}
	var bad []string
	listed := map[string]bool{}
	for _, r := range m.Renderings {
		listed[r.Path] = true
		data, held := files[r.Path]
		switch {
		case !held:
			bad = append(bad, r.Path+" is listed and not there")
		case fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != r.Written:
			bad = append(bad, r.Path+" is not the bytes of its digest")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !listed[name] {
			bad = append(bad, name+" is there and not listed")
		}
	}
	return bad
}

// Risk: the manifest's digests are wrong in the same way as the code that
// writes and re-reads them, so that code's own check agrees.
// Owner: explorer.
// Reason: only a reader that shares none of it can tell.
func TestASecondReaderHoldsTheManifestToTheCommittedFiles(t *testing.T) {
	t.Parallel()
	manifest := []byte(read(t, "", committedExport(exportManifest)))
	files := map[string][]byte{}
	for name := range tree(t, filepath.FromSlash(exportGoldens)) {
		if name = strings.TrimSuffix(name, ".golden"); name != exportManifest {
			files[name] = []byte(read(t, "", committedExport(name)))
		}
	}
	for _, name := range heldBesideTheFixture() {
		files[name] = []byte(read(t, "", committedExport(name)))
	}
	if bad := secondReader(t, manifest, files); len(bad) != 0 {
		t.Fatalf("the committed export: %v", bad)
	}

	// Planted: one changed byte of any file, and of a digest, is red.
	for _, name := range slices.Sorted(maps.Keys(files)) {
		changed := maps.Clone(files)
		changed[name] = slices.Clone(files[name])
		changed[name][0] ^= 1
		if bad := secondReader(t, manifest, changed); !slices.Equal(bad, []string{name + " is not the bytes of its digest"}) {
			t.Errorf("one byte of %s changed: %v", name, bad)
		}
	}
	at := bytes.Index(manifest, []byte(`"written_hash": "sha256:`))
	if at < 0 {
		t.Fatal("the manifest holds no written_hash to change")
	}
	changed := slices.Clone(manifest)
	digit := &changed[at+len(`"written_hash": "sha256:`)]
	if *digit == '0' {
		*digit = '1'
	} else {
		*digit = '0'
	}
	if bad := secondReader(t, changed, files); len(bad) != 1 || !strings.HasSuffix(bad[0], " is not the bytes of its digest") {
		t.Errorf("one byte of a digest changed: %v", bad)
	}
}
