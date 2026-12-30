package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// harnessFiles is the bundle plugins/lint-a/2.0.0 of a harness plugin.
func harnessFiles() map[string]string {
	return map[string]string{
		"plugin.json": `{"contract": 4, "needs": [], "kind": "harness", "name": "lint-a", "version": "2.0.0", "harness": {"folder": ".harness/rules", "index": "INDEX.md", "file_pattern": {"field": "paths", "form": "list"}, "hook": {"file": ".harness/settings.json", "event": "BeforeEdit", "matcher": "Edit|Write", "argv": ["gragas", "query", "{query}", "--file-at", "tool_input.file_path", "--hook"]}}, "wasm": "` +
			digest.Prefixed([]byte(pluginWasm)) + `"}` + "\n",
		"plugin.wasm": pluginWasm,
	}
}

// TestPluginTestRefusesALargeManifestAndALooseFile: a plugin.json over the
// bytes plugin add takes is red at C25 in both kinds, in its words, and a file
// straight in testdata/cases or testdata/recordings, which no check reads as a
// case or a recording, is named. Risk: plugin test passes a bundle plugin add
// refuses, or a test that nothing runs.
func TestPluginTestRefusesALargeManifestAndALooseFile(t *testing.T) {
	t.Parallel()
	large := func(f map[string]string) {
		f["plugin.json"] += strings.Repeat(" ", pluginbundle.MaxManifest+1-len(f["plugin.json"]))
	}
	loose := func(path string) func(map[string]string) {
		return func(f map[string]string) { f[path] = "x" }
	}
	const over = "plugin.json is 65537 bytes, over the 65536 it may hold"
	const aCase, aRecording = "testdata/cases/notes.txt", "testdata/recordings/notes.txt"
	for _, c := range []struct {
		name    string
		harness bool
		change  func(map[string]string)
		check   int
		said    string
	}{
		{"a large manifest of a tool", false, large, model.PluginOpenerCheck, over},
		{"a large manifest of a harness", true, large, model.PluginOpenerCheck, over},
		{"a loose case of a tool", false, loose(aCase), 6, aCase},
		{"a loose case and no case folder", false, func(f map[string]string) {
			for p := range f {
				if strings.HasPrefix(p, "testdata/cases/") {
					delete(f, p)
				}
			}
			f[aCase] = "x"
		}, 6, aCase},
		{"a loose recording of a tool", false, loose(aRecording), 18, aRecording},
		{"a loose recording where entries is not provided", false, func(f map[string]string) {
			f["plugin.json"] = strings.Replace(f["plugin.json"], `"provides": ["entries", "plan"]`, `"provides": ["plan"]`, 1)
			f[aRecording] = "x"
		}, 18, aRecording},
		{"a loose case of a harness", true, loose(aCase), model.PluginIdleCheck, aCase},
		{"a loose recording of a harness", true, loose(aRecording), model.PluginIdleCheck, aRecording},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := pluginBundle()
			if c.harness {
				files = harnessFiles()
			}
			c.change(files)
			got, _ := pluginRun(t, files, pluginModule(t, files, nil))
			i := slices.IndexFunc(got.Checks, func(k model.PluginCheck) bool { return k.N == c.check })
			if i < 0 {
				t.Fatalf("no C%d in %+v", c.check, got.Checks)
			}
			if k := got.Checks[i]; k.Status != model.CheckFailed || !strings.Contains(strings.Join(k.What, "\n"), c.said) {
				t.Errorf("C%d is %s %v, want failed and saying %q", k.N, k.Status, k.What, c.said)
			}
		})
	}
}
