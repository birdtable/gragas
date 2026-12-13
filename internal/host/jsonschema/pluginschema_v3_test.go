package jsonschema_test

import (
	"os"
	"path"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The plugin contract 3 schemas, contract/plugin/v3: the JSON manifest of a
// tool and of a harness, the plugin lock, and the wire with its merge
// operation. Nothing reads them yet: the readers, the host and the generated
// types come after, and contract 2 stands beside them until they do.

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
