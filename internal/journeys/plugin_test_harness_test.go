package journeys

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// The modules below are WebAssembly written out by hand, section by section:
// nothing is built.

// idleModule is a command whose _start returns at once.
const idleModule = "\x00asm\x01\x00\x00\x00" +
	"\x01\x04\x01\x60\x00\x00" + // type () -> ()
	"\x03\x02\x01\x00" + // one function of it
	"\x07\x0a\x01\x06_start\x00\x00" + // exported as _start
	"\x0a\x04\x01\x02\x00\x0b" // its body: end

// printingModule is a command that writes the byte x to standard output.
const printingModule = "\x00asm\x01\x00\x00\x00" +
	"\x01\x0c\x02\x60\x04\x7f\x7f\x7f\x7f\x01\x7f\x60\x00\x00" + // fd_write's type and () -> ()
	"\x02\x23\x01\x16wasi_snapshot_preview1\x08fd_write\x00\x00" +
	"\x03\x02\x01\x01" +
	"\x05\x03\x01\x00\x01" + // one page of memory
	"\x07\x13\x02\x06memory\x02\x00\x06_start\x00\x01" +
	"\x0a\x0f\x01\x0d\x00\x41\x01\x41\x00\x41\x01\x41\x08\x10\x00\x1a\x0b" + // fd_write(1, 0, 1, 8)
	"\x0b\x13\x01\x00\x41\x00\x0b\x0d\x0c\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00x" // one iovec of x

// exitingModule is a command that ends with exit code 3.
const exitingModule = "\x00asm\x01\x00\x00\x00" +
	"\x01\x08\x02\x60\x01\x7f\x00\x60\x00\x00" + // proc_exit's type and () -> ()
	"\x02\x24\x01\x16wasi_snapshot_preview1\x09proc_exit\x00\x00" +
	"\x03\x02\x01\x01" +
	"\x07\x0a\x01\x06_start\x00\x01" +
	"\x0a\x08\x01\x06\x00\x41\x03\x10\x00\x0b" // proc_exit(3)

// harnessBundle is the manifest of the harness plugin fixture 1.0.0 over
// module.
func harnessBundle(module string) string {
	return `{"contract": 4, "needs": [], "kind": "harness", "name": "fixture", "version": "1.0.0", ` +
		`"harness": {"folder": ".harness/rules", "index": "INDEX.md", "file_pattern": {"field": "paths", "form": "list"}, ` +
		`"hook": {"file": ".harness/settings.json", "event": "BeforeEdit", "matcher": "Edit|Write", "argv": ["gragas", "query", "{query}", "--file-at", "tool_input.file_path", "--hook"]}}, ` +
		`` + wasmLine([]byte(module))
}

// TestPluginTestHoldsAHarnessToSixChecks: plugin test reads a harness
// plugin's bundle by its kind, holds it to C1, C2, C3, C5, C25 and C26, and a
// module that does anything at all, or a folder of tests, is red. Risk: a
// tool's plugin whose manifest says harness leaves its conformance checks.
func TestPluginTestHoldsAHarnessToSixChecks(t *testing.T) {
	t.Parallel()
	good := harnessBundle(idleModule)
	replaced := func(old, replacement string) string {
		out := strings.Replace(good, old, replacement, 1)
		if out == good {
			t.Fatalf("the manifest holds no %s", old)
		}
		return out
	}
	for _, row := range []struct {
		name     string
		manifest string
		module   string
		file     string
		failed   []int
	}{
		{name: "a harness that passes", manifest: good, module: idleModule},
		{name: "a feature", manifest: replaced(`"needs": []`, `"needs": ["plan-rounds"]`), module: idleModule, failed: []int{2, 25}},
		{name: "a hook that runs something else", manifest: replaced(`"gragas", "query"`, `"gragas", "prove"`), module: idleModule, failed: []int{25}},
		{name: "a wrong digest", manifest: good, module: printingModule, failed: []int{3, 26}},
		{name: "a module that answers", manifest: harnessBundle(printingModule), module: printingModule, failed: []int{26}},
		{name: "a module that ends with another code", manifest: harnessBundle(exitingModule), module: exitingModule, failed: []int{26}},
		{name: "a case folder", manifest: good, module: idleModule, file: "testdata/cases/1-plan/request.json", failed: []int{26}},
		{name: "a recording folder", manifest: good, module: idleModule, file: "testdata/recordings/1.0.0/out.txt", failed: []int{26}},
		{name: "a tool whose manifest says harness", manifest: strings.Replace(harnessBundle(printingModule), `"needs": []`, `"needs": [], "provides": ["plan"]`, 1), module: printingModule, failed: []int{1, 26}},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			project := testenv.TempDir(t)
			const bundle = "plugins/fixture/1.0.0/"
			files := map[string]string{bundle + "plugin.json": row.manifest, bundle + "plugin.wasm": row.module}
			if row.file != "" {
				files[bundle+row.file] = "{}\n"
			}
			put(t, project, files)
			r := pluginRun(t, project, "80", "plugins/fixture/1.0.0", "--json")
			var got struct {
				Kind   string `json:"kind"`
				Checks []struct {
					N      int      `json:"n"`
					Status string   `json:"status"`
					What   []string `json:"what"`
				} `json:"checks"`
			}
			if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
				t.Fatalf("plugin test answered no document: %v\n%s%s", err, r.stdout, r.stderr)
			}
			var ran, failed []int
			for _, c := range got.Checks {
				ran = append(ran, c.N)
				switch c.Status {
				case "failed":
					failed = append(failed, c.N)
				case "passed":
				default:
					// A manifest that C1 does not read leaves the checks of
					// its fields not run.
					if !slices.Contains(row.failed, 1) {
						t.Errorf("C%d is %s: %q", c.N, c.Status, c.What)
					}
				}
			}
			if got.Kind != "harness" || !slices.Equal(ran, []int{1, 2, 3, 5, 25, 26}) {
				t.Errorf("kind %q, checks %v; want harness and C1, C2, C3, C5, C25, C26\n%s", got.Kind, ran, r.stdout)
			}
			if !slices.Equal(failed, row.failed) {
				t.Errorf("failed checks %v, want %v\n%s", failed, row.failed, r.stdout)
			}
			if (r.code == 0) != (len(row.failed) == 0) {
				t.Errorf("exit code %d with failed checks %v\n%s", r.code, failed, r.stdout)
			}
			// The board names the kind too.
			if text := pluginRun(t, project, "80", "plugins/fixture/1.0.0"); !strings.Contains(text.stdout+text.stderr, "a harness plugin") {
				t.Errorf("the board does not say it judged a harness plugin\n%s%s", text.stdout, text.stderr)
			}
		})
	}
}
