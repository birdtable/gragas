package journeys

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-proc/sandbox"
	testenv "github.com/birdtable/go-testkit"
)

// standinAdded puts the standin plugin, which says its config is standin.conf,
// into a folder of dir, and adds and approves it there.
func standinAdded(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	standinApproved(t, dir, env, `"provides": ["entries", "build"], "delivery": "none", "extends": false, "warning": false, "code_configs": [], "config": {"files": ["standin.conf"]}, "build": {"requires": [], "names": ["standin.conf"], "inputs": [], "mark": true, "own": "project.conf"}`)
}

// standinApproved is standinAdded with the manifest members that say what the
// plugin does.
func standinApproved(t *testing.T, dir string, env map[string]string, does string) {
	t.Helper()
	module, err := os.ReadFile(pluginBuild(t))
	if err != nil {
		t.Fatal(err)
	}
	manifest := `{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], ` + does + `, ` +
		`"programs": [{"id": "standin", "path": "bin/standin", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + sha256Of(module) + `"}` + "\n"
	folder := filepath.Join("vendor", "standin", "1.0.0")
	put(t, filepath.Join(dir, folder), map[string]string{"plugin.json": manifest, "plugin.wasm": string(module)})
	ends(t, "plugin add", run(t, dir, env, "plugin", "add", folder, "--apply"), 0, "done")
	shown := run(t, dir, env, "plugin", "approve", "standin@1.0.0")
	digest := recordDigest.FindString(shown.stdout + shown.stderr)
	if digest == "" {
		t.Fatalf("plugin approve shows no digest\n%s%s", shown.stdout, shown.stderr)
	}
	ends(t, "plugin approve", run(t, dir, env, "plugin", "approve", "standin@1.0.0", "--digest", digest, "--apply"), 0, "done")
}

// standinBound binds base.errors.1 to the standin beside its task binding, and
// installs the standin in the book, so that the release holds its preset.
func standinBound(t *testing.T, s builtSource) {
	t.Helper()
	const (
		errs  = "core/base/rules/errors.jsonl"
		tools = "tools.jsonl"
		task  = `{"description":"task"`
		bound = `{"tool":"task","target":"config","entry":"gate"`
	)
	write(t, s.book, tools, replaced(t, read(t, s.book, tools), task,
		`{"description":"standin","hand_written_presets":false,"tool_id":"standin"}`+"\n"+task, 1))
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), bound,
		`{"tool":"standin","target":"source","entry":"errcheck","severity":"error","rung":2,"run_point":"push"},`+bound, 1))
	standinAdded(t, s.book, s.env)
	commitAll(t, s.book, s.env)
}

// TestCheckJudgesAConfigByItsPluginAgainstTheReleasesPreset: below a pin of a
// built release, check reads a tool's config by the release's approved plugin and holds
// it to the preset the release ships: held, weaker and gone. Risk: a config
// weaker than the release's passes, or a config of the project's own that says
// more is a finding.
func TestCheckJudgesAConfigByItsPluginAgainstTheReleasesPreset(t *testing.T) {
	t.Parallel()
	dir, env := builtProject(t, standinBound)
	// check reads a config by its plugin only behind the network block, which
	// the settings turn on and a host may not give.
	// The program that says its version lies outside the project, where the
	// settings name it. A host that sets no block where its system has one is
	// red, by intent.
	tools, err := confine.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := testenv.Build("./internal/host/tool/testdata/standin/prog").Install(t, tools, "standin")
	settings := env["GRAGAS_CONFIG"]
	before := read(t, filepath.Dir(settings), filepath.Base(settings))
	filestest.WriteFile(t, settings, []byte(before+"sandbox: netblock\ntool-paths:\n  "+rootName(t, dir)+":\n    standin@1.4.2: "+program+"\n"))
	block, err := sandbox.Check(sandbox.Folders{}, "")
	if err != nil {
		if !errors.Is(err, sandbox.ErrNoSystem) {
			t.Fatalf("sandbox.Check: %v, want a block, or a system that has none", err)
		}
		ends(t, "with no block", run(t, dir, env, "check"), 4, "standin rules were not checked")
		return
	}
	if !block.Network {
		t.Fatalf("sandbox.Check: a block that leaves the network, %+v", block)
	}
	for _, c := range []struct {
		name, config string
		code         int
		wants        []string
	}{
		{"held, with more of its own", "errcheck error\nown\n", 0, []string{"done"}},
		{"weaker", "errcheck info\n", 1, []string{"base.errors.1", "errcheck"}},
		{"gone", "own\n", 1, []string{"base.errors.1", "errcheck"}},
	} {
		filestest.WriteFile(t, filepath.Join(dir, "standin.conf"), []byte(c.config))
		ends(t, c.name, run(t, dir, env, "check"), c.code, c.wants...)
	}
}
