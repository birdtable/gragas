package journeys

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// releaseWritten is the files of the release folder release --apply writes of
// the releasable book, and the book and its environment.
func releaseWritten(t *testing.T) (files map[string]string, book string, env map[string]string) {
	t.Helper()
	env = ruleEnv(t)
	shortFolders(t, env)
	book = filepath.Join(testenv.TempDir(t), "book")
	put(t, book, releasable(t))
	gitIn(t, book, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	commitAll(t, book, env)
	out := testenv.TempDir(t)
	r := run(t, book, env, "release", "--releases", out, "--checkers", builtCheckers(t), "--apply")
	ends(t, "release --apply", r, 0, "done")
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", out, len(written), err)
	}
	return folderFiles(t, filepath.Join(out, written[0].Name())), book, env
}

// TestAGoProjectListsNoPackageOfAReleaseInstalledBelowIt: with the release
// under node_modules, "go list ./..." names the project's own package alone,
// and without the release's go.mod it names the installed folders too.
// Risk: a Go project whose build and tests take a rulebook's files as its own.
func TestAGoProjectListsNoPackageOfAReleaseInstalledBelowIt(t *testing.T) {
	t.Parallel()
	files, _, env := releaseWritten(t)
	files["pairs/a/good.go"] = "package good\n"
	project := newFolder(t)
	installed := filepath.Join(project, "node_modules", "rules")
	put(t, installed, files)
	put(t, project, map[string]string{"go.mod": "module example.com/app\n", "app.go": "package app\n"})
	list := func() string {
		cmd := exec.CommandContext(t.Context(), "go", "list", "./...")
		cmd.Dir = project
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off", homeKey+"="+env[homeKey])
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list ./...: %v", err)
		}
		return strings.TrimSpace(string(out))
	}
	if got := list(); got != "example.com/app" {
		t.Errorf("go list ./... = %q; want the project's own package alone", got)
	}
	if err := os.Remove(filepath.Join(installed, "go.mod")); err != nil {
		t.Fatal(err)
	}
	if got := list(); !strings.Contains(got, "node_modules/rules/pairs/a") {
		t.Errorf("without the release's go.mod go list ./... = %q; want the installed folder listed, or this test shows nothing", got)
	}
}

// TestAReleaseWithNoGoModStillInstallsAndUpgrades: a tag whose tree has no
// go.mod is pinned by init and moved to by upgrade, for only the steps that
// make a release ask for the file.
// Risk: a project refused over a release made before gragas wrote one.
func TestAReleaseWithNoGoModStillInstallsAndUpgrades(t *testing.T) {
	t.Parallel()
	files, _, env := releaseWritten(t)
	delete(files, "go.mod")
	var named struct{ Name, Version string }
	if err := json.Unmarshal([]byte(files["rulebook.json"]), &named); err != nil || named.Name == "" {
		t.Fatalf("the release's rulebook.json names no release: %v", err)
	}
	const next = "9.0.0"
	source := filepath.Join(testenv.TempDir(t), "source")
	tag := func(version string) {
		put(t, source, files)
		commitAll(t, source, env)
		gitIn(t, source, env, "tag", "-a", "-m", "release "+named.Name+" "+version+"\n\nfingerprint: "+fingerprintOf(t, files), "v"+version)
	}
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, source, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, source, "gc.auto", "0")
	gittest.SetConfig(t, source, "maintenance.auto", "false")
	tag(named.Version)
	for _, at := range []string{"rulebook.json", "package.json"} {
		files[at] = strings.ReplaceAll(files[at], named.Version, next)
	}
	tag(next)

	project := newFolder(t)
	r := run(t, project, env, "init", "--kind", "project", "--rulebook", named.Name, "--from", filepath.ToSlash(source),
		"--version", named.Version, "--tags", "part:base", "--publisher", "alex", "--apply")
	ends(t, "init from a tag with no go.mod", r, 0, "done")
	r = run(t, project, env, "upgrade", "--to", next, "--apply")
	ends(t, "upgrade to a tag with no go.mod", r, 0, "done")
	if pin := read(t, project, filepath.Join(".gragas", "pin.json")); !strings.Contains(pin, next) {
		t.Errorf("the pin after the upgrade is\n%s\nwant release %s", pin, next)
	}
}
