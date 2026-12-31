package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/assets"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestMain is the held child first, as main is: a test binary of this
// package started with exit.HeldWord or exit.ProbeWord is that start, never
// the package's tests.
func TestMain(m *testing.M) {
	if code, ok := blockedChild(); ok {
		os.Exit(code)
	}
	os.Exit(configtest.NoLeaks(configtest.MainHosted(letGo{m})))
}

// letGo is the package's tests and then one look at what they left: a store
// that is closed has removed its private folder and let go of its lock, so
// none is there when the run ends. Risk: a store no one closes, which a system
// that removes open files hides and Windows ends the run on, with no test
// named. Planted: a rulebook loaded through main's store with its handle
// closed and the store left open (red here on Linux too).
type letGo struct{ m *testing.M }

func (l letGo) Run() int {
	code := l.m.Run()
	left, err := filepath.Glob(filepath.Join(os.TempDir(), "gragas-work*", "store-*[0-9a-f]"))
	if err == nil && len(left) == 0 {
		return code
	}
	fmt.Fprintf(os.Stderr, "the tests ran, and a store was not closed: its folder is still there: %q (%v)\n", left, err)
	return max(code, 1)
}

// newTree is a Tree that is closed when t ends, before t's temporary folders
// are removed: Windows refuses to remove a folder that is held open, and a
// Tree holds every root it opened. It asks first for the look at what t
// leaves open, which so comes after the close and before the folders go.
func newTree(t testing.TB) *hostfs.Tree {
	t.Helper()
	configtest.NoOpenFiles(t)
	tr := &hostfs.Tree{}
	t.Cleanup(func() {
		if err := tr.Close(); err != nil {
			t.Errorf("close the tree: %v", err)
		}
	})
	return tr
}

// TestTheStateFolderWalksTrustTheConfiguredMounts: main hands the lock and the
// file journal the configured
// mounts, as it hands the sandbox and git, so their walks of the state folder
// trust a nosuid disk GRAGAS_MOUNTS names, as every other walk does. Risk: a
// state folder on such a disk refused, with a fix line that names the
// setting the person already set. Planted: one of the two left without
// them (red here).
func TestTheStateFolderWalksTrustTheConfiguredMounts(t *testing.T) {
	t.Parallel()
	cfg := config.Config{StateDir: testenv.TempDir(t), Mounts: []string{"/work/disk"}}
	w := testWorld(t, nil, cfg)
	l, lok := w.Lock.(*hostfs.Lock)
	f, fok := w.FileJournal.(hostfs.FileJournal)
	if !lok || !fok || !slices.Equal(f.Mounts, cfg.Mounts) || !slices.Equal(l.Mounts, cfg.Mounts) {
		t.Errorf("the lock and the file journal trust %v; want each to trust the configured %v", [][]string{l.Mounts, f.Mounts}, cfg.Mounts)
	}
}

// TestMainFindsTheTableOfEndingsWhole: the check main makes before anything
// runs passes on the table internal/exit builds, so a built gragas never stops
// on it. Risk: a table go-run/exit refuses, found by a person
// running gragas and not by a test.
func TestMainFindsTheTableOfEndingsWhole(t *testing.T) {
	t.Parallel()
	if err := endings(); err != nil {
		t.Errorf("main's check of the table: %v", err)
	}
}

// TestMainOpensThePlaceholderPageThroughAssets: the Assets port main fills
// answers the explorer's page, and a development build's page is the
// placeholder with its marker, not a page that pretends to work.
func TestMainOpensThePlaceholderPageThroughAssets(t *testing.T) {
	t.Parallel()
	held := testWorld(t, nil, config.Config{}).Assets
	// after task explorer-copy the build embeds that copy, which has no
	// placeholder page to open
	if assets.Explorer(held) == assets.Marked {
		return
	}
	page, err := held.Read("explorer/index.html")
	if err != nil {
		t.Fatalf("Read(explorer/index.html) = %v", err)
	}
	if !strings.Contains(string(page), assets.PlaceholderMarker) {
		t.Errorf("a development build's explorer page lacks the marker %q", assets.PlaceholderMarker)
	}
}

// TestTheStepsPortLooksWhereTheSettingsSayFirst: the Steps adapter main
// fills takes the settings' tool-paths as the first step of its locate order
// and the tools file's tools as its last, so a tool both place where nothing
// is says it looked at each, in that order, and is not ready; and a manifest
// that grants no program for its tool matches port.ErrGrant. Nothing is started: there
// is no file.
func TestTheStepsPortLooksWhereTheSettingsSayFirst(t *testing.T) {
	t.Parallel()
	// A root no folder is at: absolute, and nonexistent. A root and the paths under it are in the
	// slash form the model holds them in.
	root := filepath.ToSlash(filepath.Join(testenv.TempDir(t), "nowhere"))
	at, machine := path.Join(root, "lint-a"), path.Join(root, "machine", "lint-a")
	cfg := config.Config{Settings: config.Settings{ToolPaths: map[string]map[string]string{root: {"lint-a@1.0.0": at}}},
		Machine: config.Machine{Tools: map[string]string{"lint-a@1.0.0": machine}}}
	grant := plugin.Tool{Tool: "lint-a", Programs: []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0 <2.0.0", VersionArgv: []string{"--version"}}}}}
	scope := func(m plugin.Tool) plugin.Scope {
		return plugin.Scope{Manifest: m, Root: model.Root(root), OwnPlace: true, Floor: plugin.LevelIsolated,
			Note:    func(context.Context, plugin.Noted) error { return nil },
			Scratch: model.Scratch{Dir: filepath.ToSlash(testenv.TempDir(t)), Level: model.Isolated, Seconds: 60}}
	}
	_, err := tools(cfg, 0, nil, sandboxFor(cfg, nil), nil).Bind(t.Context(), scope(grant))
	if tried := "tried settings " + at + ", tools-file " + machine; !errors.Is(err, port.ErrStepNotReady) || !strings.Contains(err.Error(), tried) {
		t.Errorf("Bind of a tool the settings and the tools file place at nothing: %v, want not ready, naming %q", err, tried)
	}
	none := plugin.Tool{Tool: "lint-a"}
	if _, err := tools(cfg, 0, nil, sandboxFor(cfg, nil), nil).Bind(t.Context(), scope(none)); !errors.Is(err, port.ErrGrant) {
		t.Errorf("Bind of a manifest that grants no program for its tool: %v, want port.ErrGrant", err)
	}
}

// TestARunWithNoGitNamesItsSettingsFile: the History port of a run whose settings name no git answers where to name
// one. Planted failure: root.ErrNoGit handed on, which names no file.
func TestARunWithNoGitNamesItsSettingsFile(t *testing.T) {
	t.Parallel()
	cfg := config.Config{SettingsFile: "user-config/settings.json"}
	_, err := historyFor(cfg, nil)("run")
	if !errors.Is(err, root.ErrNoGit) || !strings.Contains(model.NameGitAfter(err), cfg.SettingsFile) {
		t.Errorf("historyFor with no git: %v; want root.ErrNoGit naming %s", err, cfg.SettingsFile)
	}
}

// TestHistoryForReachesTheRealGitTheSettingsName: the History port main hands
// a run answers who the repository commits as, through the real git named by
// programs.git. Planted failure: historyFor returning a port with no git behind
// it, or ignoring the setting.
//
// serial: it sets the home variable appdirs names (HomeVar: the one config
// reads, and a system's own, so historyFor's git finds the account's identity
// where the system keeps it), which historyFor reads from the process (main.go),
// so it runs before the package's parallel tests resume.
func TestHistoryForReachesTheRealGitTheSettingsName(t *testing.T) {
	home := testenv.TempDir(t)
	filestest.WriteFile(t, filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = A Person\n\temail = a@example.test\n"))
	// The home variable appdirs names is set, and git is handed its home by
	// value alone, go-gitrun's gitenv.Home of the Home historyFor gives
	// over gitenv.Env, which reads nothing of this process: no
	// other variable of this process reaches git (the git adapter's
	// TestTheChildsEnvironmentIsBare), so a Home read from another name, or
	// none, hands git no home, and Who answers no name.
	t.Setenv(config.HomeVar, home)
	dir := testenv.TempDir(t)
	root, err := newTree(t).Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var cfg config.Config
	cfg.Settings.Programs.Git = configtest.Git(t)
	h, err := historyFor(cfg, nil)("dry-run")
	if err != nil {
		t.Fatalf("historyFor = %v", err)
	}
	who, err := h.Who(t.Context(), root)
	if err != nil || who.Name != "A Person" || who.Email != "a@example.test" {
		t.Errorf("Who = %+v, %v; want A Person <a@example.test>", who, err)
	}
}

// TestHistoryForWithNoGitInTheSettingsIsErrNoGit: the settings naming no git
// give root.ErrNoGit and never a git found on PATH (A48, cli.config.12).
// Planted failure: a LookPath fallback, which would answer a port here.
func TestHistoryForWithNoGitInTheSettingsIsErrNoGit(t *testing.T) {
	t.Parallel()
	if h, err := historyFor(config.Config{}, nil)("dry-run"); !errors.Is(err, root.ErrNoGit) || h != nil {
		t.Errorf("historyFor = %v, %v; want root.ErrNoGit", h, err)
	}
}

// TestARelativeHomeGivesGitNoAccountConfig: a HOME that is not absolute makes
// git read the account's config from the folder it runs in, which is the
// repository, so a file the head commits would be read as the account's own
// (the review's probe P1). historyFor hands git no home then, and Who answers
// that none is configured. Planted failure: Home: os.Getenv(config.HomeVar) as it is,
// which answers the planted name.
//
// serial: it sets the home variable appdirs names, which historyFor reads from
// the process (main.go), so it runs before the package's parallel tests resume.
func TestARelativeHomeGivesGitNoAccountConfig(t *testing.T) {
	repo := testenv.TempDir(t)
	if err := os.Mkdir(filepath.Join(repo, "planted"), 0o700); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(repo, "planted", ".gitconfig"), []byte("[user]\n\tname = Planted Name\n\temail = planted@example.test\n"))
	root, err := newTree(t).Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(config.HomeVar, "planted")
	var cfg config.Config
	cfg.Settings.Programs.Git = configtest.Git(t)
	h, err := historyFor(cfg, nil)("dry-run")
	if err != nil {
		t.Fatalf("historyFor = %v", err)
	}
	if who, err := h.Who(t.Context(), root); err == nil {
		t.Errorf("Who = %+v: a config the repository holds was read as the account's", who)
	}
}

// TestAccountHomeIsAnAbsoluteCleanPathOrNone: the spellings of HOME handed to
// git. Planted failure: returning h as it is.
func TestAccountHomeIsAnAbsoluteCleanPathOrNone(t *testing.T) {
	t.Parallel()
	home := filepath.Join(testenv.TempDir(t), "a")
	const sep = "/"
	for h, want := range map[string]string{home: home, "planted": "", "./a": "", home + sep + ".." + sep + "a": "", home + sep: "", home + "\n": "", home + "\x1b[0m": ""} {
		if got := accountHome(h); got != want {
			t.Errorf("accountHome(%q) = %q, want %q", h, got, want)
		}
	}
}

// TestMainHandsTheWorldAPluginHost (arch.ports.5): main's world
// always carries Plugins, from host, so core and the CLI glue never test it
// for nil. A program with no plugin installed gets the host's own answer
// (an empty list, port.ErrNotInstalled on an Open), not a nil port.
func TestMainHandsTheWorldAPluginHost(t *testing.T) {
	t.Parallel()
	if testWorld(t, nil, config.Config{StateDir: testenv.TempDir(t)}).Plugins == nil {
		t.Error("main's world has no Plugins; want host's")
	}
}

// TestDiagnosticsOffATerminalStayOneLineEach: standard error that is a pipe
// gets no width, so a refusal's refused: line longer than any screen reaches
// the script that reads it as one line. On a terminal it
// is broken to the measured width: the owner pty journey's narrow runs hold
// that. Planted failure: diagnostics given a width off a terminal, the line is
// broken.
func TestDiagnosticsOffATerminalStayOneLineEach(t *testing.T) {
	t.Parallel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	d := diagnostics(w)
	if d.Width() != 0 {
		t.Errorf("diagnostics on a pipe have width %d, want none", d.Width())
	}
	line := "refused: " + strings.Repeat("a staged field with no history line ", 6)
	if err := d.Say(line); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != line+"\n" {
		t.Errorf("a pipe got %q, want the line whole: %q", got, line+"\n")
	}
}
