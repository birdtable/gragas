package pluginbundle_test

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// contractsIn is every contract number the schema at path holds a manifest
// to: the const of each property named contract.
func contractsIn(t *testing.T, path string) []int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var out []int
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if p, ok := x["contract"].(map[string]any); ok {
				if n, ok := p["const"].(float64); ok {
					out = append(out, int(n))
				}
			}
			for _, y := range x {
				walk(y)
			}
		case []any:
			for _, y := range x {
				walk(y)
			}
		}
	}
	walk(doc)
	slices.Sort(out)
	return slices.Compact(out)
}

// The published schemas say a plugin of the contract before is refused by a
// line naming both numbers. The refusal of a bundle with a plugin.yaml names
// the numbers those two schemas hold. Risk: the engine moves on a contract and
// this line, which reads nothing of the bundle's manifest, names the old one.
func TestTheRefusalOfAPluginYAMLNamesTheSchemasContracts(t *testing.T) {
	t.Parallel()
	before := contractsIn(t, "../../contract/plugin/v2/manifest.schema.json")
	now := contractsIn(t, "../../contract/plugin/v3/manifest.schema.json")
	if len(before) != 1 || len(now) != 1 {
		t.Fatalf("the schemas hold contracts %v and %v; want one each", before, now)
	}
	_, err := pluginbundle.Judge(standin(), locked(nil, wasm(), model.File{Path: "plugin.yaml", Data: []byte("contract: 2\n")}))
	for _, want := range []string{"is of contract " + strconv.Itoa(before[0]) + ", with a plugin.yaml", "this gragas reads contract " + strconv.Itoa(now[0])} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Judge = %v, want it to say %q", err, want)
		}
	}
}
