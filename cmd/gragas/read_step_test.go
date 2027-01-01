package main

import (
	"context"
	"maps"
	"path"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// folderSandbox gives a config read a real folder to run in and runs nothing.
type folderSandbox struct{ dir string }

func (s folderSandbox) Prepare(_ context.Context, p model.Prepare) (model.Scratch, error) {
	return model.Scratch{Dir: s.dir, Level: model.Isolated, Seconds: p.Seconds}, nil
}
func (folderSandbox) Release(model.Scratch) error   { return nil }
func (folderSandbox) Sweep() (int, []string, error) { return 0, nil, nil }
func (folderSandbox) Left() (int, error)            { return 0, nil }
func (folderSandbox) Works(context.Context) error   { return nil }

// TestAPluginsReadStepReadsTheProjectsFileThroughTheProgramsOwnTree: a check
// with a plugin whose plan asks for a read step, over the tree, the writer and
// the history the program wires. The disk's tree lists no tracked files, so
// they come from the index, and where the index cannot say, the rules are not
// checked and the reason is named. The plugin is a stand-in: nothing is loaded.
// Planted: the disk's tree listing model.Tracked (the first two rows red); the
// scratch folder not opened (the same two); no submodule refused by the index's
// mark (every submodule row red); the plugin reading from the project's folder
// and not from the repository's root (both rows of a project in a folder red).
func TestAPluginsReadStepReadsTheProjectsFileThroughTheProgramsOwnTree(t *testing.T) {
	t.Parallel()
	const listed = ""
	// a book read from source holds no preset, which is said beside what the
	// read itself met
	const unheld = "golangci-lint rules were not checked: the release holds no preset standin.conf of golangci-lint"
	const refused = "vendored/.golangci.yaml the read matches is in the submodule vendored"
	// of a project in a folder the submodule is named from the repository's top
	const below = "services/a/vendored/.golangci.yaml the read matches is in the submodule services/a/vendored,"
	for _, c := range []struct {
		name string
		// project is the project's folder in the repository; conf is the
		// config's path in the project.
		project, conf string
		repository    bool
		extra         map[string]string // files of the project
		// submodule is the folder, in the project, the index holds a gitlink
		// for, with a config in it on disk.
		submodule string
		want      string // what check says of the rules, "" for checked
	}{
		{name: "the project is the repository", conf: ".golangci.yaml", want: listed},
		// a check reads the config at the repository's top, and the read lists the
		// index from there, so a project in a folder is read as a whole
		// repository is
		{name: "the project is a folder of one", project: "services/a", conf: "../../.golangci.yaml", want: listed},
		{name: "a submodule below holds a match", conf: ".golangci.yaml", submodule: "vendored",
			extra: map[string]string{".gitmodules": "[submodule \"x\"]\n\tpath = vendored\n\turl = ../x\n"}, want: refused},
		{name: "its path is quoted", conf: ".golangci.yaml", submodule: "vendored",
			extra: map[string]string{".gitmodules": "[submodule \"x\"]\n\tpath = \"vendored\"\n"}, want: refused},
		{name: "its path has a comment", conf: ".golangci.yaml", submodule: "vendored",
			extra: map[string]string{".gitmodules": "[submodule \"x\"]\n\tpath = vendored # ours\n"}, want: refused},
		{name: "it is named on one line", conf: ".golangci.yaml", submodule: "vendored",
			extra: map[string]string{".gitmodules": "[submodule \"x\"] path = vendored\n"}, want: refused},
		{name: "no .gitmodules names it", conf: ".golangci.yaml", submodule: "vendored", want: refused},
		{name: "the project is a folder and .gitmodules at the top", project: "services/a", conf: "../../.golangci.yaml", submodule: "vendored",
			extra: map[string]string{"../../.gitmodules": "[submodule \"x\"]\n\tpath = services/a/vendored\n"}, want: below},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			folder := func(port.Ports) port.Sandbox { return folderSandbox{dir: testenv.TempDir(t)} }
			got, rounds, _ := checkWithAReadStep(t, c.project, c.conf, c.submodule, c.extra, folder)
			if c.want == listed && (rounds < 2 || strings.Count(got, "golangci-lint rules were not checked") != 1 || !strings.Contains(got, unheld)) {
				t.Fatalf("the read step did not run after %d plan calls; check said:\n%s", rounds, got)
			}
			if c.want != listed && (!strings.Contains(got, "golangci-lint rules were not checked") || !strings.Contains(got, c.want)) {
				t.Fatalf("check must say the rules were not checked: %q; it said:\n%s", c.want, got)
			}
		})
	}
}

// madeFolders is a sandbox that keeps the folders it made.
type madeFolders struct {
	port.Sandbox
	dirs []string
}

func (s *madeFolders) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	sc, err := s.Sandbox.Prepare(ctx, p)
	if err == nil {
		s.dirs = append(s.dirs, sc.Dir)
	}
	return sc, err
}

// TestAReadStepsScratchFolderIsLetGoOfBeforeItIsReleased: the program's own
// tree and sandbox, and a read that mirrors one file into the scratch folder.
// Two things, each proved by another system. Windows does not remove a folder
// held open, so there the release fails and the rules are not checked. Every
// system: after the release the tree holds no root at the folder.
func TestAReadStepsScratchFolderIsLetGoOfBeforeItIsReleased(t *testing.T) {
	t.Parallel()
	sb := &madeFolders{}
	got, _, p := checkWithAReadStep(t, "", ".golangci.yaml", "", nil, func(p port.Ports) port.Sandbox {
		sb.Sandbox = p.Sandbox
		return sb
	})
	if strings.Count(got, "golangci-lint rules were not checked") != 1 || !strings.Contains(got, "no preset standin.conf") {
		t.Errorf("the read did not end; check said:\n%s", got)
	}
	if len(sb.dirs) == 0 {
		t.Fatal("no scratch folder was made")
	}
	for _, dir := range sb.dirs {
		// a root the tree still holds answers for the folder that is gone
		if _, err := p.Tree.Stat(model.Root(dir), "."); err == nil || !strings.Contains(err.Error(), "not opened") {
			t.Errorf("the tree still holds %s after its release: %v", dir, err)
		}
	}
}

// checkWithAReadStep is what check says of a temporary project whose plugin's
// plan reads its config, the plan calls it made and the ports it ran over,
// with the sandbox sandboxOf answers for them.
func checkWithAReadStep(t *testing.T, project, conf, submodule string, extra map[string]string, sandboxOf func(port.Ports) port.Sandbox) (string, int, port.Ports) {
	t.Helper()
	const tool = "golangci-lint"
	git := configtest.Git(t)
	_, made, _, _ := tablesProject(t)
	writeIn(t, made, "rules.jsonl", `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"base.general.1","statement":"Say why.","status":"active","strength":"must"}`+"\n")
	writeIn(t, made, "bindings.jsonl", `{"entry":"errcheck","n":1,"rule_id":"base.general.1","run_point":"commit","rung":0,"severity":"error","target":"config","tool_id":"`+tool+`"}`+"\n")
	writeIn(t, made, "tools.jsonl", `{"description":"a linter","hand_written_presets":false,"tool_id":"`+tool+`"}`+"\n")
	writeIn(t, made, "tag_matchers.jsonl", `{"matcher_kind":"declared","name":"part:base","pattern":null,"tag_id":"base"}`+"\n")

	top := testenv.TempDir(t)
	dir := filepath.Join(top, project)
	files := map[string]string{
		".gragas/pin.json":      onePin(`"name":"my-rules","source":"book"`, `"part:base"`),
		".gragas/manifest.json": `{"format":1,"parts":["base"]}` + "\n",
		conf:                    "version: '2'\n",
	}
	maps.Copy(files, extra)
	// the whole book: rulebook.json, the tables and the rule files
	for _, e := range repotest.List(t, made, "") {
		at := e.Path
		if top, _, inFolder := strings.Cut(at, "/"); e.Dir || inFolder && strings.HasPrefix(top, ".") {
			continue
		}
		if path.Ext(at) == ".json" || path.Ext(at) == ".jsonl" {
			files["book/"+at] = readIn(t, made, at)
		}
	}
	writeFiles(t, dir, files)
	for _, args := range [][]string{{"init", "-q"}, {"config", "gc.auto", "0"}, {"config", "maintenance.auto", "false"}, {"add", "-A"}} {
		configtest.MustGit(t, top, nil, args...)
	}
	if submodule != "" {
		// written after the add, so the index holds the gitlink alone
		writeFiles(t, dir, map[string]string{submodule + "/.golangci.yaml": "version: '2'\n"})
		gitlink := "160000," + strings.Repeat("1", 40) + "," + path.Join(project, submodule)
		configtest.MustGit(t, top, nil, "update-index", "--add", "--cacheinfo", gitlink)
	}

	// the sandbox names its folders by the real path
	cache, err := filepath.EvalSymlinks(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{CacheDir: cache, StateDir: filepath.Join(testenv.TempDir(t), "state")}
	cfg.Settings.Programs.Git = git
	p := testWorld(t, nil, cfg)
	root, err := p.Tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	w := porttest.NewWorld(t)
	stand := porttest.NewStandinPlugin()
	stand.Facts.Tool = tool
	// the binding is at config: a plugin that does not serve it is not planned
	stand.Facts.Targets = []plugin.Target{plugin.TargetConfig}
	stand.Facts.Config = &plugin.ToolConfig{Files: []string{".golangci.yaml"}, Project: new(true)}
	stand.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	rounds := 0
	stand.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		rounds++
		if rounds == 1 {
			return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: "**/.golangci.yaml"}}}}, nil
		}
		return plugin.PlanResponse{Final: true}, nil
	}
	stand.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "errcheck", On: true}}}, nil
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: tool, Version: "1.0.0"}, stand)
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.1.0"})
	w.SeedRead("**/.golangci.yaml", nil)
	// the project's lock names no plugin, so the program's own bundles would
	// list none: the stand-in is read beside bundles of its own world
	w.SeedBundles(string(root), nil)
	fake := w.Ports()
	p.Bundles = fake.Bundles

	plugins := coreapi.AuditPlugins{
		Plugins: fake.Plugins, Steps: fake.Steps, Sandbox: sandboxOf(p),
		FileJournal: p.FileJournal, Clock: p.Clock, Tree: p.Tree, Writer: p.Writer,
		Root: root, Command: "check", Engine: "v0.0.0-test",
		OpenHistory: func() (port.History, error) { return historyFor(cfg, nil)("check") },
	}
	checked, err := coreapi.CheckProjectAt(t.Context(), p, dir, ".gragas/pin.json", coreapi.ProjectAsk{
		Readers: coreapi.LoadReaders(p.Assets), Today: func() string { return "2026-11-22" }, Plugins: plugins,
	})
	if err != nil {
		t.Fatalf("CheckProjectAt: %v", err)
	}
	var said []string
	for _, f := range checked.Findings {
		said = append(said, f.Msg)
	}
	for _, n := range checked.NotChecked {
		said = append(said, n.Msg)
	}
	return strings.Join(said, "\n"), rounds, p
}
