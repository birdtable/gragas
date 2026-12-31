package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
)

// releasedBook is a release of a rulebook kept as tables, tagged in a bare
// repository, and an empty git folder for a project to pin it in.
func releasedBook(t *testing.T) (cfg config.Config, dir, bare, version string) {
	t.Helper()
	return releasedBookWith(t, nil)
}

// releasedBookWith is releasedBook with more added to the files of the book, a
// row or rows a file.
func releasedBookWith(t *testing.T, more map[string]string) (cfg config.Config, dir, bare, version string) {
	t.Helper()
	cfg, book, run, commit := tablesProject(t)
	if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Say how.", "--strength", "must", "--apply"); code != 0 {
		t.Fatalf("rule new: exit %d\n%s", code, said)
	}
	writeIn(t, book, "decisions.jsonl", `{"decision_id":"why","title":"Why","text":"Reasons are kept at https://someone:kumquat@host.example/r now.","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"a","decided_on":"2026-11-01"}`+"\n")
	writeIn(t, book, "example_pairs.jsonl", `{"rule_id":"base.general.2","number":1,"target":"source"}`+"\n")
	writeIn(t, book, "sources.jsonl", `{"source_id":"s1","kind":"own-decision","title":"t","locator":"decision:why"}`+"\n")
	writeIn(t, book, "rule_sources.jsonl", `{"rule_id":"base.general.2","n":1,"source_id":"s1","backs":"statement"}`+"\n")
	if code, said := run("rule", "promote", "base.general.2", "--decision", "why", "--apply"); code != 0 {
		t.Fatalf("rule promote: exit %d\n%s", code, said)
	}
	for name, rows := range more {
		was, _ := os.ReadFile(filepath.Join(book, name))
		writeIn(t, book, name, string(was)+rows)
	}
	commit()
	releases := testenv.TempDir(t)
	if code, said := run("release", "--releases", releases, "--apply"); code != 0 {
		t.Fatalf("release: exit %d\n%s", code, said)
	}
	written, err := os.ReadDir(releases)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v)", releases, len(written), err)
	}
	if code, said := run("release", "tag", filepath.Join(releases, written[0].Name()), "--apply"); code != 0 {
		t.Fatalf("release tag: exit %d\n%s", code, said)
	}
	version = written[0].Name()
	bare = filepath.ToSlash(filepath.Join(testenv.TempDir(t), "book.git"))
	// The clone and the init write both keys into their own configuration, so
	// the product's git in them runs no auto gc or maintenance.
	configtest.MustGit(t, book, nil, append([]string{"clone", "-q", "--bare", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, book, bare)...)
	configtest.MustGit(t, bare, nil, "fetch", "-q", book, "refs/tags/v"+version+":refs/tags/v"+version)
	dir = testenv.TempDir(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "gc.auto", "0"}, {"config", "maintenance.auto", "false"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	return cfg, dir, bare, version
}

// pinnedProject is a project in a folder of its own, pinned to the release of
// releasedBook.
func pinnedProject(t *testing.T) (cfg config.Config, dir, version string) {
	t.Helper()
	cfg, dir, bare, version := releasedBook(t)
	if _, code, said := loadsOf(t, cfg, dir, "init", "--kind", "project", "--rulebook", "my-rules", "--from", bare,
		"--version", version, "--tags", "part:base", "--apply"); code != 0 {
		t.Fatalf("init of the project: exit %d\n%s", code, said)
	}
	return cfg, dir, version
}

// TestAProjectsExplorerIsMadeFromThePinnedRelease: in a project the rows are
// marked released and the release's listed files go beside the page, and its
// bundle stays out.
func TestAProjectsExplorerIsMadeFromThePinnedRelease(t *testing.T) {
	t.Parallel()
	cfg, dir, version := pinnedProject(t)

	names := filepath.Join(testenv.TempDir(t), "names")
	writeIn(t, filepath.Dir(names), "names", listedName+"\n")
	w := testWorld(t, nil, cfg)
	host, _ := w.Tree.(*hostfs.Tree)
	git, err := gitFor(cfg, host, nil, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	w.Medium, w.Remote = git, git
	root, err := host.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	w.Assets = builtFor(w.Assets, "v1.2.3")
	export := func(packaging, out string) {
		t.Helper()
		got, err := coreapi.ExplorerExport(t.Context(), w, model.ExplorerRequest{
			Packaging: packaging, Out: filepath.ToSlash(out), Here: root, Pinned: true, PinFile: config.PinFile,
			NamesFile: names, Engine: "v1.2.3", Run: nextRun(),
		}, coreapi.Releases{Cache: config.ReleasesDir(cfg.CacheDir)}, jsonschema.Embedded(w.Assets, contractSchemas),
			func([]string) (string, error) { return "", nil })
		if err != nil || got.Word != model.Done || !got.Released || got.Version != version {
			t.Fatalf("explorer %s: %v %+v", packaging, err, got)
		}
	}
	out := filepath.Join(testenv.TempDir(t), "out")
	export("iframe", out)
	// the release's bundle counts its trials: the page holds them and says
	// nothing is unchecked
	if rows := outFile(t, out, "rows.json"); !strings.Contains(rows, `"rule-trials":[{"id":"base.general.`) || !strings.Contains(rows, `"not-checked":[]`) {
		t.Errorf("the rows of a release with a rule on trial:\n%s", rows)
	}
	if rows := outFile(t, out, "rows.json"); !strings.Contains(rows, `"released":true`) || !strings.Contains(rows, "base.general.1") {
		t.Errorf("the rows are not the release's:\n%s", rows)
	}
	noLoginBeside(t, out, "Reasons are kept")
	if !strings.Contains(outFile(t, out, "rulebook/"+ruleRows), "base.general.1") {
		t.Error("the release's rules are not beside the page")
	}
	if _, err := os.Stat(filepath.Join(out, "rulebook", "rulebook.json")); err != nil {
		t.Errorf("the release's rulebook.json is not beside the page: %v", err)
	}
}
