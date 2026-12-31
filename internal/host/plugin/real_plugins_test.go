package plugin

import (
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// TestRealPluginsGolangciLintBuildsASecondFile: the real golangci-lint module, asked to build a rule at report and a
// value that waits, answers with a second file. The request is the plugin's recorded case 11 with those two added, and
// the log holds the whole answer as the module wrote it. gate/ci-real-plugins.sh fetches the plugins.
// Risk: the answer gragas's tests save is written by hand, and the plugin's own is refused in a project.
func TestRealPluginsGolangciLintBuildsASecondFile(t *testing.T) {
	t.Parallel()
	fetched := os.DirFS("../../../.gragas/real-plugins/plugins")
	found, err := fs.Glob(fetched, "golangci-lint/*/plugin.wasm")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Log("left out: no plugins were fetched; gate/ci-real-plugins.sh fetches them, on GitHub Actions")
		return
	}
	wasm, err := fs.ReadFile(fetched, found[0])
	if err != nil {
		t.Fatal(err)
	}
	bundle := strings.TrimSuffix(found[0], "plugin.wasm")
	raw, err := fs.ReadFile(fetched, bundle+"testdata/cases/11-build/request.json")
	if err != nil {
		t.Fatal(err)
	}
	var request map[string]any
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	body, ok := request["body"].(map[string]any)
	if !ok {
		t.Fatalf("case 11's request has no body: %s", raw)
	}
	body["level"] = []any{map[string]any{"rule": "go.err.2", "level": "report", "folders": []any{}}}
	body["shown"] = []any{map[string]any{
		"rule": "go.err.1", "key": "errcheck", "target": "source",
		"value": map[string]any{"check-type-assertions": true}, "folders": []any{},
	}}
	stdin, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := answering(t, modes()[1], wasm)(stdin)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s asked:\n%s\nanswered:\n%s", bundle, stdin, answer)
	if !strings.Contains(string(answer), "shown.yml") {
		t.Error("the answer holds no shown.yml")
	}
}
