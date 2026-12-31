package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/host/toml"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const movedTool = "golangci-lint"

// movedList is a rulebook whose list of movedTool was read at 1.0.0 and holds
// observed, on a machine whose tool at 1.1.0 answers entries. Its one rule is
// bound to the entry bound. It answers the folder and a run of the command tree
// over it: the exit code and everything said.
func movedList(t *testing.T, observed, bound string, entries ...string) (string, func(...string) (int, string)) {
	t.Helper()
	cfg, dir, plain, _ := tablesProject(t)
	writeIn(t, dir, "rules.jsonl", `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"base.general.1","statement":"Say why.","status":"active","strength":"must"}`+"\n")
	writeIn(t, dir, "bindings.jsonl", `{"entry":"`+bound+`","n":1,"rule_id":"base.general.1","run_point":"commit","rung":1,"severity":"error","target":"source","tool_id":"`+movedTool+`"}`+"\n")
	writeIn(t, dir, "tools.jsonl", `{"description":"a linter","hand_written_presets":false,"tool_id":"`+movedTool+`"}`+"\n")
	writeIn(t, dir, movedFile, `{"version":2,"tool":"`+movedTool+`","tool_version":"1.0.0","sets":[],"observed":["`+observed+`"]}`)
	if code, said := plain("validate"); code != exit.Done && code != exit.Findings {
		t.Fatalf("control: the rulebook does not load: exit %d\n%s", code, said)
	}

	// the sandbox names its folders by the real path
	cache, err := filepath.EvalSymlinks(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg.CacheDir, cfg.StateDir = cache, filepath.Join(testenv.TempDir(t), "state")
	cfg.Settings.Programs.Git = configtest.Git(t)
	stand := porttest.NewStandinPlugin()
	stand.Facts.Tool = movedTool
	stand.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
	stand.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: movedTool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	stand.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	stand.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		var out []plugin.Entry
		for _, key := range entries {
			out = append(out, plugin.Entry{Key: key})
		}
		return plugin.EntriesResponse{Entries: out}, nil
	}
	return dir, func(args ...string) (int, string) {
		t.Helper()
		var out, diag bytes.Buffer
		o, d := term.New(term.Options{Out: &out}), term.New(term.Options{Out: &diag})
		w := testWorld(t, o, cfg)
		host := w.Tree.(*hostfs.Tree)
		say := coreapi.SayBeforeCut(host, cfg.NamesFile)
		w.Tree = inFolder{Tree: w.Tree, dir: dir}
		at, err := w.Tree.Open("")
		if err != nil {
			t.Fatal(err)
		}
		fake := porttest.NewWorld(t)
		fake.PluginsOf().Install(string(at), model.PluginRef{Name: movedTool, Version: "1.0.0"}, stand)
		fake.SeedTool(movedTool, model.Found{Path: "/tools/" + movedTool, Version: "1.1.0"})
		fake.SeedStep(movedTool, plugin.Result{Kind: plugin.KindRun})
		fake.SeedBundles(string(at), nil)
		ports := fake.Ports()
		w.Plugins, w.Bundles, w.Steps, w.Sandbox = ports.Plugins, ports.Bundles, ports.Steps, folderSandbox{cache}
		code := runTree(t.Context(), root.Process{
			Args: args, Stdout: &out, Config: cfg, Runs: hostfs.Runs{}, TOML: toml.Reader{}, World: w,
			Contract: jsonschema.Embedded(w.Assets, contractSchemas),
			Readers:  coreapi.LoadReaders(w.Assets), Tiers: coreapi.LoadTiers(w.Assets),
			Flags: o.AddFlags, Diagnostics: d, History: historyFor(cfg, say), Remote: remoteFor(cfg, host, say), Medium: mediumFor(cfg, host, say),
		})
		return code, out.String() + diag.String()
	}
}

const movedFile = "upstream/" + movedTool + ".flat.json"

// historyLines is the history of the rulebook in dir, "" for none yet.
func historyLines(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "history.jsonl"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// TestTheHistoryLineOfAMovedListPassesTheRealSchema: the yes that moves a list
// writes one line, which the history schema the program ships takes, for the
// stand-in schema of the core's tests passes any JSON. The yes after it moves no
// list and writes none.
// Risk: a line written by the yes that no later load of the rulebook can read.
func TestTheHistoryLineOfAMovedListPassesTheRealSchema(t *testing.T) {
	t.Parallel()
	dir, run := movedList(t, "alpha", "alpha", "alpha", "zeta")
	before := historyLines(t, dir)
	if code, said := run("preset", "--apply"); code != exit.Done {
		t.Fatalf("apply: exit %d:\n%s", code, said)
	}
	after := historyLines(t, dir)
	added, ok := strings.CutPrefix(after, before)
	added = strings.TrimSuffix(added, "\n")
	if !ok || added == "" || strings.Contains(added, "\n") {
		t.Fatalf("the yes added %q, want one line", added)
	}
	schema := testWorld(t, nil, config.Config{}).Schema
	if got, err := schema.Check("v3/history.schema.json", []byte(added), nil); err != nil || len(got) != 0 {
		t.Errorf("the schema refuses the line: %v, %v\n%s", got, err, added)
	}
	for _, want := range []string{`"kind":"preset-list"`, `"entity":"tool:` + movedTool + `"`, `"field":"entries"`, `"field":"tool-version"`} {
		if !strings.Contains(added, want) {
			t.Errorf("the line lacks %s:\n%s", want, added)
		}
	}
	// a line of the chain can never be taken out, and a name is a plugin's word
	if strings.Contains(added, "zeta") {
		t.Errorf("the line names an entry:\n%s", added)
	}
	if code, said := run("preset", "--apply"); code != exit.Done || historyLines(t, dir) != after {
		t.Errorf("a yes that moves no list: exit %d, history %q:\n%s", code, historyLines(t, dir), said)
	}
}

// TestAKeptListIsNotSaidWrittenAndTheCheckNamesTheBinding: a list whose gone
// entry a rule is bound to ends --check with findings, its next step starting
// with the binding, and after the yes still differs, with no history line. A run
// on a screen, with --apply and without, names the entry and its rule.
// Risk: the yes saying it wrote the list, or a check sending a person to run
// the same yes again for ever.
func TestAKeptListIsNotSaidWrittenAndTheCheckNamesTheBinding(t *testing.T) {
	t.Parallel()
	dir, run := movedList(t, "wrap-errors", "wrap-errors", "alpha")
	list, history := readIn(t, dir, movedFile), historyLines(t, dir)
	// the preset is written first, so the check is left with the list alone
	code, said := run("preset", "--apply", "--json")
	if code != exit.Done || !strings.Contains(said, `"state": "differs"`) || !strings.Contains(said, "wrap-errors is gone and bound by base.general.1") {
		t.Errorf("apply: exit %d:\n%s", code, said)
	}
	// on a screen too, where nothing is left to write
	for _, args := range [][]string{{"preset"}, {"preset", "--apply"}} {
		code, said = run(args...)
		if code != exit.Done || !strings.Contains(said, "wrap-errors is gone and bound by base.general.1") {
			t.Errorf("%v: exit %d:\n%s", args, code, said)
		}
	}
	code, said = run("preset", "--check")
	if code != exit.Findings || !strings.Contains(said, "change each binding named above, then gragas preset --apply") ||
		!strings.Contains(said, "wrap-errors is gone and bound by base.general.1") {
		t.Errorf("check: exit %d:\n%s", code, said)
	}
	if got := readIn(t, dir, movedFile); got != list || historyLines(t, dir) != history {
		t.Errorf("the list was written, or a line of it:\n%s\n%s", got, historyLines(t, dir))
	}
}
