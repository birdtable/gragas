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

// standinProviding adds and approves the standin, built here, answering the
// ops named.
func standinProviding(t *testing.T, dir string, env map[string]string, provides string) {
	t.Helper()
	standinApproved(t, dir, env, `"provides": [`+provides+`], "delivery": "none", "extends": false, "warning": false, "code_configs": [], "config": {"files": ["standin.conf"]}, "build": {"requires": [], "names": ["standin.conf"], "inputs": [], "mark": true, "own": "project.conf"}`)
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
	standinBoundProviding(t, s, `"entries", "build"`)
}

func standinBoundProviding(t *testing.T, s builtSource, provides string) {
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
	standinProviding(t, s.book, s.env, provides)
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
	if !standinRuns(t, dir, env) {
		ends(t, "with no block", run(t, dir, env, "check"), 4, "standin rules were not checked")
		return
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

// standinRuns sets up what check needs to read a config by the standin, and
// says false where the system has no network block to give.
func standinRuns(t *testing.T, dir string, env map[string]string) bool {
	t.Helper()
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
	addSettings(t, env["GRAGAS_CONFIG"], map[string]any{
		"sandbox":    "netblock",
		"tool-paths": map[string]any{rootName(t, dir): map[string]string{"standin@1.4.2": program}},
	})
	block, err := sandbox.Check(sandbox.Folders{}, "")
	if err != nil {
		if !errors.Is(err, sandbox.ErrNoSystem) {
			t.Fatalf("sandbox.Check: %v, want a block, or a system that has none", err)
		}
		return false
	}
	if !block.Network {
		t.Fatalf("sandbox.Check: a block that leaves the network, %+v", block)
	}
	return true
}
