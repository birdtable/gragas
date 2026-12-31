package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// kilnTool is a linter gragas does not name, put into a project by a package
// manager it does not name either: kiln, which keeps each package in a cell, a
// folder whose name holds the version.
const kilnTool = "kilnlint"

// kilnWiring is placedWiring for it, with the path of a cell.
const kilnWiring = placedWiring + `, "installed_at": ["kiln/cells/` + kilnTool + `-{version}/cell.toml"]`

// kilnCell is that path at version.
func kilnCell(version string) string {
	return "kiln/cells/" + kilnTool + "-" + version + "/cell.toml"
}

// newKilnSource is newPlacingSource for a rulebook whose rules are kilnlint's:
// what gragas learns of the linter and of kiln is the rulebook's data and the
// plugin's manifest.
func newKilnSource(t *testing.T, env map[string]string) builtSource {
	t.Helper()
	files := map[string]string{}
	for name, body := range releasable(t) {
		files[strings.ReplaceAll(name, "golangci-lint", kilnTool)] = strings.ReplaceAll(body, "golangci-lint", kilnTool)
	}
	s := builtSourceOf(t, env, files)
	serveTool(t, s.book, func(args ...string) result { return run(t, s.book, env, args...) }, kilnTool, kilnTool, kilnWiring)
	commitAll(t, s.book, env)
	return s
}

// kilnProject is a project set up on r by init, which holds kilnlint at version
// and, where a project's programs are looked for, programs of its name that
// write the file ran when they are run. ran lies outside the project.
func kilnProject(t *testing.T, s builtSource, r builtRelease, version string) (dir, ran string) {
	t.Helper()
	dir, ran = newFolder(t), filepath.Join(testenv.TempDir(t), "ran")
	put(t, dir, map[string]string{kilnCell(version): "a package kiln installed\n"})
	for _, folder := range []string{".", "bin", "kiln/bin", "kiln/cells/" + kilnTool + "-" + version, "node_modules/.bin"} {
		at := filepath.Join(dir, filepath.FromSlash(folder))
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		program := configtest.OwnSteps().Program(t, at, kilnTool, fake.WriteFile(ran, "ran\n"))
		// the program does write the file, or its absence below says nothing
		if said, err := configtest.RunWords(t, []string{program}); err != nil {
			t.Fatalf("run the planted program: %v\n%s", err, said)
		}
		if err := os.Remove(ran); err != nil {
			t.Fatalf("the planted program of %s wrote no file: %v", folder, err)
		}
	}
	ends(t, "init --apply", run(t, dir, s.env, append(s.initGoArgs(r), "--apply")...), 0, "done")
	return dir, ran
}

// unrun fails the journey where a planted program was run by what came before.
func unrun(t *testing.T, ran, after string) {
	t.Helper()
	if _, err := os.Lstat(ran); err == nil {
		t.Fatalf("%s ran a program of the project", after)
	}
}

// TestALinterOfAnUnnamedPackageManagerIsHeldByItsPluginAlone: the built binary
// over a project whose linter and package manager gragas has no word of. The
// plugin and the rulebook's data are enough: init places the linter's config,
// check asks for the linter in CI and is content with a step that runs it, and
// holds the installed version to the versions the plugin serves, with nothing
// said inside them, a check that ends not ready outside them, since a must rule
// stands on the linter, and a line that the version was not checked where two are
// installed.
//
// Risk: a linter is served only where gragas knows its package manager.
func TestALinterOfAnUnnamedPackageManagerIsHeldByItsPluginAlone(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newKilnSource(t, env)
	dir, _ := kilnProject(t, source, source.release(t, ""), "1.4.0")
	placed := ".gragas/presets/" + kilnTool + "/" + presetFile
	if got := read(t, dir, placed); got == "" {
		t.Errorf("init placed an empty %s", placed)
	}

	const step, versions = `no CI step runs "` + kilnTool, "versions its plugin serves"
	const flow = "on:\n  pull_request:\n  merge_group:\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n"
	says := func(what string, want, not []string) result {
		t.Helper()
		r := run(t, dir, env, "check")
		got := flat(r.stdout + r.stderr)
		for _, s := range want {
			if !strings.Contains(got, s) {
				t.Errorf("%s: check lacks %q\n%s%s", what, s, r.stdout, r.stderr)
			}
		}
		for _, s := range not {
			if strings.Contains(got, s) {
				t.Errorf("%s: check says %q\n%s%s", what, s, r.stdout, r.stderr)
			}
		}
		return r
	}
	put(t, dir, map[string]string{".github/workflows/ci.yml": flow})
	says("a workflow without the linter", []string{step}, []string{versions})
	put(t, dir, map[string]string{".github/workflows/ci.yml": flow + "      - run: " + kilnTool + " --config " + placed + "\n"})
	says("a version the plugin serves", nil, []string{step, versions})

	if err := os.Rename(filepath.Join(dir, "kiln", "cells", kilnTool+"-1.4.0"), filepath.Join(dir, "kiln", "cells", kilnTool+"-2.0.0")); err != nil {
		t.Fatal(err)
	}
	outside := says("a version the plugin does not serve", []string{kilnTool + " 2.0.0, installed in the folder .", versions, "not judged: base.errors.1, go.layout.2",
		"names no kind, so these rules are undecided: go.errors.1"}, nil)
	ends(t, "a version the plugin does not serve", outside, 4, "not ready")
	put(t, dir, map[string]string{kilnCell("1.4.0"): "a second one\n"})
	says("two versions", []string{kilnTool + ": its version was not checked", "2 files or folders fit"}, []string{kilnTool + " 2.0.0", kilnTool + " 1.4.0"})
}

// TestNoCommandRunsAProjectsProgramToLearnItsVersion: a project holds programs
// of the linter's name, each of which writes a file when it is run, and after
// init, check and upgrade the file is not there.
//
// Risk: a version is learnt by running what a project's folders hold.
func TestNoCommandRunsAProjectsProgramToLearnItsVersion(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newKilnSource(t, env)
	first := source.release(t, "")
	dir, ran := kilnProject(t, source, first, "2.0.0")
	unrun(t, ran, "init")
	r := run(t, dir, env, "check")
	unrun(t, ran, "check")
	if want := kilnTool + " 2.0.0, installed in the folder ."; !strings.Contains(flat(r.stdout+r.stderr), want) {
		t.Fatalf("check did not look at the version, so this shows nothing: no %q\n%s%s", want, r.stdout, r.stderr)
	}
	const targets = "core/base/rules/targets.jsonl"
	write(t, source.book, targets, replaced(t, read(t, source.book, targets), `of its own.","strength":"should"`, `of its own.","strength":"must"`, 1))
	commitAll(t, source.book, env)
	source.release(t, first.folder)
	run(t, dir, env, "upgrade")
	unrun(t, ran, "upgrade")
	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--apply"), 0, "done")
	unrun(t, ran, "upgrade --apply")
}
