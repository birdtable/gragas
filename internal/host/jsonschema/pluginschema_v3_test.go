package jsonschema_test

import (
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The plugin contract 3 schemas, contract/plugin/v3: the JSON manifest of a
// tool and of a harness, the plugin lock, and the wire with its merge
// operation. These tests hold them by their examples, their shapes and their
// caps alone: no reader, host or generated type uses them, and contract 2
// stands beside them.

const (
	pluginDirV3      = "../../../contract/plugin/v3"
	pluginExamplesV3 = "../../testdata/plugin-v3"
)

func pluginFilesV3() []string {
	return []string{"wire.schema.json", "manifest.schema.json", "lock.schema.json"}
}

// pluginKindsV3 is each new kind with examples and the schema it is checked against.
func pluginKindsV3() map[string]string {
	return map[string]string{
		"manifest":       "contract/plugin/v3/manifest.schema.json",
		"lock":           "contract/plugin/v3/lock.schema.json",
		"request":        "contract/plugin/v3/check-request.json",
		"merge.request":  "contract/plugin/v3/check-merge.request.json",
		"merge.response": "contract/plugin/v3/check-merge.response.json",
	}
}

func pluginSchemaV3(t *testing.T) port.Schema {
	t.Helper()
	var files []model.File
	for _, n := range pluginFilesV3() {
		b, err := os.ReadFile(path.Join(pluginDirV3, n))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, model.File{Path: "contract/plugin/v3/" + n, Data: b})
	}
	for _, k := range []string{"request", "merge.request", "merge.response"} {
		files = append(files, model.File{Path: "contract/plugin/v3/check-" + k + ".json", Data: []byte(`{"$ref": "wire.schema.json#/$defs/` + k + `"}`)})
	}
	s, err := jsonschema.New(files)
	if err != nil {
		t.Fatalf("the plugin contract 3 schemas do not compile: %v", err)
	}
	return s
}

// TestThePluginContract3SchemasHoldTheirExamples: a tool, a go vet shaped
// tool, a merging tool, a harness with its pattern field and a wire request
// with the merge operation validate; each
// planted break is red with its problem: contract 2, a missing folder, an
// unnamed delivery, a run line that is not printable words, a merge with no
// project file, a lock with a digest that is not sha256.
func TestThePluginContract3SchemasHoldTheirExamples(t *testing.T) {
	t.Parallel()
	kinds := slices.Sorted(func(yield func(string) bool) {
		for k := range pluginKindsV3() {
			if !yield(k) {
				return
			}
		}
	})
	checkExamplesIn(t, pluginSchemaV3(t), pluginExamplesV3, kinds, pluginKindsV3())
}

// TestThePluginContract3SchemasUseOnlyShapesWITCanSay: contract 3 keeps
// contract 2's rule, with the new fields.
func TestThePluginContract3SchemasUseOnlyShapesWITCanSay(t *testing.T) {
	t.Parallel()
	for _, n := range pluginFilesV3() {
		if got := witProblems(readJSON(t, path.Join(pluginDirV3, n)), n); len(got) > 0 {
			t.Errorf("%s: %q", n, got)
		}
	}
}

// uncappedV3 is the strings and lists the contract 3 schemas leave without a
// cap, each with the reason it is open, as uncapped is for contract 2.
func uncappedV3() map[string]string {
	return map[string]string{
		"wire.schema.json/$defs/bytes/properties/text":                                  "the codec's cap in bytes",
		"wire.schema.json/$defs/bytes/properties/base64":                                "the codec's cap in bytes",
		"wire.schema.json/$defs/merge.response/properties/files/items/properties/text":  "the codec's cap in bytes",
		"wire.schema.json/$defs/preset.response/properties/files/items/properties/text": "the codec's cap in bytes",
		"wire.schema.json/$defs/request/properties/features/items":                      "a feature name the engine writes; the list is capped",
		"manifest.schema.json/$defs/ascii":                                              "a fragment; each field that refers to it has its own maxLength",
		"manifest.schema.json/$defs/shown":                                              "a fragment; each field that refers to it has its own maxLength",
		"lock.schema.json/$defs/shown":                                                  "a fragment; each field that refers to it has its own maxLength",
	}
}

// TestEveryPluginContract3StringAndListHasItsCap: every string a contract 3
// schema names has a maxLength, an enum or a const, and every list a maxItems
// or uniqueItems over an enum, but the few named open with their reason; so a
// cap taken out is red here, and a name left open that is capped since is red.
func TestEveryPluginContract3StringAndListHasItsCap(t *testing.T) {
	t.Parallel()
	open := uncappedV3()
	var all []string
	for _, n := range pluginFilesV3() {
		doc := readJSON(t, path.Join(pluginDirV3, n))
		if got := capProblems(doc, n, open); len(got) > 0 {
			t.Errorf("%q", got)
		}
		all = append(all, capProblems(doc, n, nil)...)
	}
	for at, why := range open {
		if !slices.ContainsFunc(all, func(p string) bool { return strings.HasPrefix(p, at+": ") }) {
			t.Errorf("%s is named open (%s), and the schema caps it: take its line out of uncappedV3()", at, why)
		}
	}
}

// TestTheShownClassOfContract3RefusesEveryControlFormatAndSeparator: the v3
// manifest's class of text a person reads or a path names, checked alone,
// refuses U+2028, U+2029 and U+007F, with U+009B, U+200B, U+202E and U+FEFF,
// and takes plain text. Against a class that leaves one of them out, its row
// is red.
func TestTheShownClassOfContract3RefusesEveryControlFormatAndSeparator(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(path.Join(pluginDirV3, "manifest.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := jsonschema.New([]model.File{
		{Path: "contract/plugin/v3/manifest.schema.json", Data: b},
		{Path: "contract/plugin/v3/check-shown.json", Data: []byte(`{"$ref": "manifest.schema.json#/$defs/shown"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, doc string
		refused   bool
	}{
		{"plain text", `"node_modules/lint-a"`, false},
		{"U+2028, a line separator", `"a\u2028b"`, true},
		{"U+2029, a paragraph separator", `"a\u2029b"`, true},
		{"U+007F, DEL", `"a\u007fb"`, true},
		{"U+009B, the one-character CSI", `"a\u009b2K"`, true},
		{"U+200B, a zero-width space", `"a\u200bb"`, true},
		{"U+202E, a right-to-left override", `"a\u202eb"`, true},
		{"U+FEFF", `"a\ufeffb"`, true},
	} {
		ps, err := s.Check("contract/plugin/v3/check-shown.json", []byte(c.doc), nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := len(ps) > 0; got != c.refused {
			t.Errorf("%s: refused %v, want %v (%v)", c.name, got, c.refused, ps)
		}
	}
}

// TestAScriptGrantsManifestNamesAScopedPackage: an interpreted script's
// manifest names a scoped npm package, "@" opening a step, and nowhere else in
// one; a climb, a rooted path and a backslash stay refused beside it.
func TestAScriptGrantsManifestNamesAScopedPackage(t *testing.T) {
	t.Parallel()
	s := pluginSchemaV3(t)
	base := string(encode(t, docs(t, readJSON(t, path.Join(pluginExamplesV3, "manifest.valid.json")))[0]))
	const from = `"manifest":"node_modules/lint-a/package.json","script_at"`
	if !strings.Contains(base, from) {
		t.Fatalf("the valid manifest holds no %s to plant in", from)
	}
	for manifest, taken := range map[string]bool{
		"node_modules/@commitlint/cli/package.json": true,
		"node_modules/@biomejs/biome/package.json":  true,
		"@scope/package.json":                       true,
		"node_modules/lint@a/package.json":          false,
		"node_modules/@@scope/package.json":         false,
		"node_modules/@/package.json":               false,
		"node_modules/@../package.json":             false,
		"node_modules/@scope/../package.json":       false,
		"/node_modules/@scope/package.json":         false,
		`node_modules\\@scope\\package.json`:        false,
	} {
		doc := strings.Replace(base, from, `"manifest":"`+manifest+`","script_at"`, 1)
		ps, err := s.Check(pluginKindsV3()["manifest"], []byte(doc), nil)
		if err != nil {
			t.Fatalf("%s: %v", manifest, err)
		}
		if (len(ps) == 0) != taken {
			t.Errorf("manifest %s: problems %v, want taken %v", manifest, ps, taken)
		}
	}
}
