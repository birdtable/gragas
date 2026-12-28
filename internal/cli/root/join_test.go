package root

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// inFolder is a tree whose working folder ("" for Open) is a folder of the
// world, so a test can stand below a repository's root.
type inFolder struct {
	port.Tree
	folder string
}

func (f inFolder) Open(dir string) (model.Root, error) {
	if dir == "" {
		dir = f.folder
	}
	root, err := f.Tree.Open(dir)
	if err != nil {
		return "", fmt.Errorf("open %q: %w", dir, err)
	}
	return root, nil
}

// noTOML reads no document: these tests reach no .gitleaks.toml.
type noTOML struct{}

func (noTOML) Read([]byte) (map[string]any, error) { return nil, nil }

const (
	pinFile = ".gragas/pin.json"
	pinBody = `{"format":1,"rulebooks":[{"name":"example","source":"book"}],"tags":["part:go"]}` + "\n"
	gitFile = "gitdir: x\n"
)

// joined is the session of a run in folder, over a world that holds each of
// roots (a folder and its files).
func joined(t *testing.T, folder string, roots map[string]map[string]string) kitSession {
	t.Helper()
	w := porttest.NewWorld(t)
	for dir, files := range roots {
		w.Seed(dir, files)
	}
	ports := w.Ports()
	ports.Tree = inFolder{ports.Tree, folder}
	remote := func(string) (port.Remote, error) { return ports.Remote, nil }
	return kitSession{&session{p: Process{World: ports, Remote: remote, Medium: worldMedium(ports), TOML: noTOML{}}}}
}

// TestHoldsRulebookIsAStatOfTheWorkingFolderOnly: a rulebook.yaml in the
// folder is the gate; one above it, or none, is not.
func TestHoldsRulebookIsAStatOfTheWorkingFolderOnly(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		roots map[string]map[string]string
		want  bool
	}{
		{"in the folder", map[string]map[string]string{"/w/repo": {"rulebook.yaml": "x\n", ".git": gitFile}}, true},
		{"in the folder, as rulebook.json", map[string]map[string]string{"/w/repo": {"rulebook.json": "x\n", ".git": gitFile}}, true},
		{"only above the folder", map[string]map[string]string{"/w/repo": {"rulebook.yaml": "x\n", ".git": gitFile}, "/w/repo/sub": {"a.txt": "a\n"}}, false},
		{"none", map[string]map[string]string{"/w/repo": {"a.txt": "a\n", ".git": gitFile}}, false},
	} {
		folder := "/w/repo"
		if len(c.roots) == 2 {
			folder = "/w/repo/sub"
		}
		got, err := joined(t, folder, c.roots).HoldsRulebook(t.Context())
		if err != nil || got != c.want {
			t.Errorf("%s: HoldsRulebook = %t, %v; want %t", c.name, got, err, c.want)
		}
	}
}

// TestHoldsPinStopsAtTheRepositoryRoot: a pin in the folder or below the
// repository's root up to it is the project's; one above the folder that
// holds .git is another project's; no .git above looks to the top.
func TestHoldsPinStopsAtTheRepositoryRoot(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		folder string
		roots  map[string]map[string]string
		want   bool
	}{
		{"a pin above the repository's root", "/w/repo/sub", map[string]map[string]string{"/w": {pinFile: pinBody}, "/w/repo": {".git": gitFile}, "/w/repo/sub": {"a.txt": "a\n"}}, false},
		{"a pin in the repository's root", "/w/repo/sub", map[string]map[string]string{"/w/repo": {pinFile: pinBody, ".git": gitFile}, "/w/repo/sub": {"a.txt": "a\n"}}, true},
		{"a pin in the folder", "/w/repo/sub", map[string]map[string]string{"/w/repo": {".git": gitFile}, "/w/repo/sub": {pinFile: pinBody}}, true},
		{"a pin and no .git above", "/w/sub", map[string]map[string]string{"/w": {pinFile: pinBody}, "/w/sub": {"a.txt": "a\n"}}, true},
		{"only a pin.yaml, which is no pin", "/w/repo/sub", map[string]map[string]string{"/w/repo": {".gragas/pin.yaml": pinBody, ".git": gitFile}, "/w/repo/sub": {"a.txt": "a\n"}}, false},
		{"no pin", "/w/repo", map[string]map[string]string{"/w/repo": {".git": gitFile}}, false},
	} {
		got, err := joined(t, c.folder, c.roots).HoldsPin(t.Context())
		if err != nil || got != c.want {
			t.Errorf("%s: HoldsPin = %t, %v; want %t", c.name, got, err, c.want)
		}
	}
}

// TestCheckProjectEndsOnTheProjectsOwnWords: a pin that names a source that
// is not there, and a pin with no repository around it, end the project
// check not ready in the project's words, not on the rulebook's.
func TestCheckProjectEndsOnTheProjectsOwnWords(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		folder string
		roots  map[string]map[string]string
		says   string
	}{
		{"a source not there", "/w/repo", map[string]map[string]string{"/w/repo": {pinFile: pinBody, ".git": gitFile}}, "book"},
		{"no .git above the pin", "/w/sub", map[string]map[string]string{"/w": {pinFile: pinBody}, "/w/sub": {"a.txt": "a\n"}}, "no .git"},
	} {
		_, ref, err := joined(t, c.folder, c.roots).CheckProject(t.Context(), kit.CheckRun{})
		if ref != nil || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: CheckProject = %v, %v; want ErrNotReady naming %q", c.name, ref, err, c.says)
		}
	}
}

// TestCheckProjectStopsWhereTheFolderDoesNotOpenAgain: the check opens the
// working folder twice, and where the second time fails it judges nothing.
// Risk: a check that goes on with no plugin and says so in a row alone.
func TestCheckProjectStopsWhereTheFolderDoesNotOpenAgain(t *testing.T) {
	t.Parallel()
	k := joined(t, "/w/repo", map[string]map[string]string{"/w/repo": {pinFile: pinBody, ".git": gitFile}})
	k.s.p.World.Tree = &opensOnce{Tree: k.s.p.World.Tree}
	got, ref, err := k.CheckProject(t.Context(), kit.CheckRun{})
	if ref != nil || err == nil || errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "the working folder could not be opened") || len(got.Findings)+len(got.NotChecked) != 0 {
		t.Errorf("CheckProject = %+v, %v, %v; want the folder not opened and nothing judged", got, ref, err)
	}
}

// opensOnce is a Tree that opens one folder, once.
type opensOnce struct {
	port.Tree
	opened bool
}

func (o *opensOnce) Open(dir string) (model.Root, error) {
	if o.opened {
		return "", errors.New("cannot be opened")
	}
	o.opened = true
	return o.Tree.Open(dir)
}

// TestTheCheckIsHandedTheWorldsPluginsAndTheFoldersRoot (step 8):
// the session gives the check the plugin port and the ports a read of a config
// is run and journalled through, the folder's root and the run's engine, for the
// command check; a world with no Plugins port gives none, and the check reads by
// the adapter alone.
// Risk: a check that is wired to no plugin, so an installed one is never asked.
func TestTheCheckIsHandedTheWorldsPluginsAndTheFoldersRoot(t *testing.T) {
	t.Parallel()
	k := joined(t, "/w/repo", map[string]map[string]string{"/w/repo": {"a.txt": "a\n"}})
	world := k.s.p.World
	// The plugins are the world's, opened once a command.
	once := coreapi.OpenOnce(world.Plugins)
	want := func(who string, got coreapi.AuditPlugins) {
		t.Helper()
		if !reflect.DeepEqual(got.Plugins, once) || got.Steps != world.Steps || got.Sandbox != world.Sandbox || got.FileJournal != world.FileJournal || got.Clock != world.Clock {
			t.Errorf("%s: %+v, want the world's own ports", who, got)
		}
		if got.Plugins == nil || got.Steps == nil || got.Sandbox == nil || got.FileJournal == nil || got.Clock == nil || got.OpenHistory == nil {
			t.Errorf("%s: %+v, want every port the read runs through", who, got)
		}
		if got.Root == "" || got.Command != "check" || got.Engine == "" {
			t.Errorf("%s: %+v, want a root, the command check and the engine's stamp", who, got)
		}
	}
	want("auditPlugins", k.s.auditPlugins("/w/repo"))
	// The project check's ask carries it (the mutant that drops it leaves an
	// installed plugin never asked).
	want("the project check's ask", k.projectAsk("/w/repo").Plugins)
	// A folder that cannot be opened has no root, and the check then reads no
	// tool through a plugin (the audit's own empty-Root answer).
	k.s.p.World.Tree = unopenable{k.s.p.World.Tree}
	if got := k.s.auditPlugins("/w/repo"); got.Root != "" {
		t.Errorf("for a folder that cannot be opened, auditPlugins = %+v, want no Root", got)
	}
}

// TestTheSandboxSettingReachesTheChecksReads: with sandbox: netblock the
// check's reads are told their sandboxed runs are held, and without it not.
func TestTheSandboxSettingReachesTheChecksReads(t *testing.T) {
	t.Parallel()
	for setting, want := range map[string]bool{"netblock": true, "none": false} {
		k := joined(t, "/w/repo", map[string]map[string]string{"/w/repo": {"a.txt": "a\n"}})
		k.s.p.Config.Settings.Sandbox = setting
		if got := k.s.auditPlugins("/w/repo").Reads.Blocked; got != want {
			t.Errorf("sandbox: %s gives Blocked = %t, want %t", setting, got, want)
		}
	}
}

// unopenable is a Tree that opens no folder.
type unopenable struct{ port.Tree }

func (unopenable) Open(string) (model.Root, error) { return "", errors.New("cannot be opened") }

// TestCheckOfARulebookFolderIsNotTheProjectsAbove: check in a folder that
// holds a rulebook.json, under a pin, takes that book's road and fails on a
// broken one.
// Risk: the folder is taken for a part of the project above, and a broken book
// is never read.
func TestCheckOfARulebookFolderIsNotTheProjectsAbove(t *testing.T) {
	t.Parallel()
	j := newJournal(t, nil, "check")
	j.sc.out.Seed("/w/repo", map[string]string{pinFile: pinBody, ".git": gitFile})
	j.sc.out.Seed("/w/repo/sub", map[string]string{"rulebook.json": "x\n"})
	j.sc.out.SeedStore(porttest.StoreSeed{Refuses: errors.New("a broken line")})
	j.p.World.Tree = inFolder{j.p.World.Tree, "/w/repo/sub"}
	code := j.run()
	said := j.told() + sayOf(j)
	if code == exit.Done || !strings.Contains(said, "a broken line") {
		t.Errorf("exit %d, want the folder's own book refused\n%s", code, said)
	}
}
