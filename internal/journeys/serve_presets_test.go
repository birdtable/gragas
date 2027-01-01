package journeys

import (
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// presetFile is the file the stand-in writes as golangci-lint's preset: release 1
// ships no built-in adapter, so a preset is written by an installed
// plugin, and the manifest below names this one file.
const presetFile = "standin.conf"

// presetOf is where the presets journeys look for golangci-lint's preset.
func presetOf(dir string) string {
	return filepath.Join(dir, "presets", "golangci-lint", presetFile)
}

// servePresets installs and approves, in the repository at dir, the stand-in as
// the plugin of golangci-lint that writes its preset, by do: each argument list
// is one command of the binary run in dir (a crash seed hands in its child, whose
// clock is fixed, so every root holds the same history). The bundle lies below
// the repository, so the lock names it by a relative path.
func servePresets(t *testing.T, dir string, do func(args ...string) result) {
	t.Helper()
	servePresetsExtending(t, dir, do, false)
}

// servePresetsExtending is servePresets with the manifest's extends given: a
// project's preset is the file of a plugin that extends, and a plugin that
// does not has its file copied once, which a project's preset does not make.
func servePresetsExtending(t *testing.T, dir string, do func(args ...string) result, extends bool) {
	t.Helper()
	servePresetsWired(t, dir, do, "standin", `"delivery": "none", "extends": `+strconv.FormatBool(extends))
}

// placedWiring is the wiring of a tool that cannot extend an installed build:
// its preset is placed in the project and its command line points at the file.
const placedWiring = `"delivery": "place", "extends": false, "place": ["` + presetFile + `"], "setting": {"file": "` + presetFile + `", "argv": ["--config", "{file}"]}`

// servePresetsWired is servePresets with the manifest's members that say how a
// project takes the preset, as JSON members with no comma around them, and the
// plugin's name: a release ships a plugin under its tool's name alone.
func servePresetsWired(t *testing.T, dir string, do func(args ...string) result, name, wiring string) {
	t.Helper()
	servePlugin(t, dir, do, servedPlugin{name, "golangci-lint", `"build"`, wiring})
}

// servePresetsProviding is servePresetsWired with the operations the manifest
// says the plugin provides, as JSON strings with no brackets around them.
func servePresetsProviding(t *testing.T, dir string, do func(args ...string) result, name, provides, wiring string) {
	t.Helper()
	servePlugin(t, dir, do, servedPlugin{name, "golangci-lint", provides, wiring})
}

// serveTool is servePresetsWired for the plugin of tool.
func serveTool(t *testing.T, dir string, do func(args ...string) result, name, tool, wiring string) {
	t.Helper()
	servePlugin(t, dir, do, servedPlugin{name, tool, `"build"`, wiring})
}

// servedPlugin is a plugin as its manifest says it: its name, its tool, the
// operations it provides and how a project takes its preset, the last two as JSON
// with nothing around them.
type servedPlugin struct{ name, tool, provides, wiring string }

// servedManifest is the manifest of p with module as its wasm.
func servedManifest(p servedPlugin, module []byte) string {
	name, tool, provides, wiring := p.name, p.tool, p.provides, p.wiring
	own := ""
	if strings.Contains(wiring, `"extends": false`) {
		own = `, "own": "project.conf"`
	}
	var needs []string
	if strings.Contains(wiring, `"installed_at"`) {
		needs = append(needs, `"installed-at"`)
	}
	if strings.Contains(wiring, `"judges"`) {
		needs = append(needs, `"judges"`)
	}
	if strings.Contains(wiring, `"run_line_config"`) {
		needs = append(needs, `"run-line-config"`)
	}
	return `{"contract": 4, "needs": [` + strings.Join(needs, ", ") + `], "kind": "tool", "name": "` + name + `", "version": "1.0.0", "tool": "` + tool + `", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": [` + provides + `], ` + wiring + `, "warning": false, ` +
		`"programs": [{"id": "` + tool + `", "path": "bin/` + tool + `", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "build": {"requires": [], "names": ["` + presetFile + `"], "inputs": [], "mark": true` + own + `}, "wasm": "` + sha256Of(module) + `"}` + "\n"
}

// servePlugin serves the presets of the plugin p. A wiring that names what
// judges a rule, or says where the tool is installed, has the manifest name that
// feature.
func servePlugin(t *testing.T, dir string, do func(args ...string) result, p servedPlugin) {
	t.Helper()
	serveModule(t, dir, do, p, configtest.StandinWasm(t))
}

// serveModule is servePlugin with module as the plugin's wasm.
func serveModule(t *testing.T, dir string, do func(args ...string) result, p servedPlugin, module []byte) {
	t.Helper()
	name := p.name
	manifest := servedManifest(p, module)
	from := path.Join("author", name, "1.0.0")
	folder := filepath.Join(dir, filepath.FromSlash(from))
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, folder, map[string]string{"plugin.json": manifest, "plugin.wasm": string(module)})
	if r := do("plugin", "add", from, "--apply"); r.code != 0 {
		t.Fatalf("plugin add: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	ref := name + "@1.0.0"
	shown := do("plugin", "approve", ref)
	m := recordDigest.FindString(shown.stdout + shown.stderr)
	if m == "" {
		t.Fatalf("plugin approve shows no digest\n%s%s", shown.stdout, shown.stderr)
	}
	if r := do("plugin", "approve", ref, "--digest", m, "--apply"); r.code != 0 {
		t.Fatalf("plugin approve: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// servedBy is servePresets run through the binary with env.
func servedBy(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	servePresets(t, dir, func(args ...string) result { return run(t, dir, env, args...) })
}
