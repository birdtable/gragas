package plugin

import (
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// TestRealPluginsAstGrepTimesAnUntouchedProject: the real ast-grep module builds the plugin's own untouched request
// and compares the built files with a project that sets nothing of its own, and the log holds how long one call of
// each takes, the module compiled before. No time is judged. gate/ci-real-plugins.sh fetches the plugins.
// Risk: the time told of the module is that of the plugin's native code, which says nothing of the module's.
func TestRealPluginsAstGrepTimesAnUntouchedProject(t *testing.T) {
	t.Parallel()
	fetched := os.DirFS("../../../.gragas/real-plugins/plugins")
	found, err := fs.Glob(fetched, "ast-grep/*/plugin.wasm")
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
	raw, err := fs.ReadFile(fetched, strings.TrimSuffix(found[0], "plugin.wasm")+"testdata/untouched/request.json")
	if err != nil {
		t.Fatal(err)
	}
	var build map[string]any
	if err := json.Unmarshal(raw, &build); err != nil {
		t.Fatal(err)
	}
	// the recorded request predates these fields, which the module asks for
	for key, empty := range map[string]any{"inputs": []any{}, "mark": "gragas:preset", "changed": []any{}, "left_out": []any{}, "level": []any{}, "own": []any{}, "shown": []any{}} {
		if _, ok := build[key]; !ok {
			build[key] = empty
		}
	}
	call := answering(t, modes()[1], wasm)
	ask := func(op string, body map[string]any) map[string]json.RawMessage {
		t.Helper()
		stdin, err := json.Marshal(map[string]any{"contract": 4, "features": []string{}, "op": op, "body": body})
		if err != nil {
			t.Fatal(err)
		}
		// A clock is the Clock port's alone, so the testing package times the call.
		var out []byte
		took := testing.Benchmark(func(b *testing.B) {
			b.Helper()
			for b.Loop() {
				out, err = call(stdin)
			}
		})
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		var answer struct {
			OK map[string]json.RawMessage `json:"ok"`
		}
		if err := json.Unmarshal(out, &answer); err != nil || answer.OK == nil {
			t.Fatalf("%s gave no answer: %v\n%.2000s", op, err, out)
		}
		t.Logf("ast-grep's module: one %s call over the untouched project takes %d ms, the mean of %d, beside the package's other tests", op, took.NsPerOp()/1e6, took.N)
		return answer.OK
	}
	var files []struct {
		Path string `json:"path"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(ask("build", build)["files"], &files); err != nil || len(files) == 0 {
		t.Fatalf("build gave no file: %v", err)
	}
	built := []any{}
	for _, f := range files {
		built = append(built, map[string]any{"path": f.Path, "data": map[string]any{"text": f.Text}})
	}
	got := ask("compare", map[string]any{"tool_version": build["tool_version"], "packages": build["packages"], "built": built,
		"own": []any{}, "results": []any{}})
	for _, key := range []string{"missing", "unread"} {
		if list := string(got[key]); list != "" && list != "[]" && list != "null" {
			t.Errorf("compare says %s of an untouched project: %.2000s", key, list)
		}
	}
}
