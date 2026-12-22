package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
)

// pinnedProject is a project in a folder of its own, pinned to a release of a
// rulebook kept as tables.
func pinnedProject(t *testing.T) (cfg config.Config, dir, version string) {
	t.Helper()
	cfg, book, run, commit := tablesProject(t)
	if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Say how.", "--strength", "must", "--apply"); code != 0 {
		t.Fatalf("rule new: exit %d\n%s", code, said)
	}
	writeIn(t, book, "decisions.jsonl", `{"decision_id":"why","title":"Why","text":"Reasons are kept.","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"a","decided_on":"2026-11-01"}`+"\n")
	writeIn(t, book, "example_pairs.jsonl", `{"rule_id":"base.general.2","number":1,"target":"source"}`+"\n")
	writeIn(t, book, "sources.jsonl", `{"source_id":"s1","kind":"own-decision","title":"t","locator":"decision:why"}`+"\n")
	writeIn(t, book, "rule_sources.jsonl", `{"rule_id":"base.general.2","n":1,"source_id":"s1","backs":"statement"}`+"\n")
	if code, said := run("rule", "promote", "base.general.2", "--decision", "why", "--apply"); code != 0 {
		t.Fatalf("rule promote: exit %d\n%s", code, said)
	}
	commit()
	releases := t.TempDir()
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
	bare := filepath.ToSlash(filepath.Join(t.TempDir(), "book.git"))
	// The clone and the init write both keys into their own configuration, so
	// the product's git in them runs no auto gc or maintenance.
	configtest.MustGit(t, book, nil, append([]string{"clone", "-q", "--bare", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, book, bare)...)
	configtest.MustGit(t, bare, nil, "fetch", "-q", book, "refs/tags/v"+version+":refs/tags/v"+version)
	dir = t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "gc.auto", "0"}, {"config", "maintenance.auto", "false"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	if _, code, said := loadsOf(t, cfg, dir, "init", "--kind", "project", "--rulebook", "my-rules", "--from", bare,
		"--version", version, "--parts", "base", "--apply"); code != 0 {
		t.Fatalf("init of the project: exit %d\n%s", code, said)
	}
	return cfg, dir, version
}

// TestAProjectsExplorerIsMadeFromThePinnedRelease: in a project the rows are
// marked released and the release's listed files go beside the page, without
// its bundle. The standalone page carries the project's report, its listed
// names hidden, and the iframe page carries none.
func TestAProjectsExplorerIsMadeFromThePinnedRelease(t *testing.T) {
	t.Parallel()
	cfg, dir, version := pinnedProject(t)

	names := filepath.Join(t.TempDir(), "names")
	writeIn(t, filepath.Dir(names), "names", listedName+"\n")
	w := worldOver(&hostfs.Tree{Mounts: cfg.Mounts}, nil, cfg)
	t.Cleanup(func() {
		if err := w.Store.(io.Closer).Close(); err != nil {
			t.Errorf("close the store: %v", err)
		}
	})
	host, _ := w.Tree.(*hostfs.Tree)
	git, err := gitFor(cfg, host, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	w.Medium, w.Remote = git, git
	root, err := host.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	w.Assets = builtFor(w.Assets, "v1.2.3")
	export := func(packaging, out string) model.ExplorerExport {
		t.Helper()
		got, err := coreapi.ExplorerExport(t.Context(), w, model.ExplorerRequest{
			Packaging: packaging, Out: filepath.ToSlash(out), Here: root, Pinned: true, PinFile: config.PinFile,
			Report: config.ProjectPath(config.ProjectReport, ""), NamesFile: names, Engine: "v1.2.3", Run: nextRun(),
		}, coreapi.Releases{Cache: config.ReleasesDir(cfg.CacheDir)}, jsonschema.Embedded(w.Assets, contractSchemas),
			func([]string) (string, error) { return "", nil })
		if err != nil || got.Word != model.Done || !got.Released || got.Version != version {
			t.Fatalf("explorer %s: %v %+v", packaging, err, got)
		}
		return got
	}
	// no report yet: the block stays empty, and the here view says why
	alone := filepath.Join(t.TempDir(), "alone")
	export("standalone", alone)
	if page := outFile(t, alone, "index.html"); !strings.Contains(page, emptyReport) {
		t.Errorf("the page of a project with no report:\n%s", page)
	}
	writeIn(t, filepath.Join(dir, ".gragas"), "report.json", `{"package":"`+listedName+` </script>"}`)
	got := export("standalone", alone)
	if !got.Report {
		t.Error("the answer does not say the page carries the report")
	}
	page := outFile(t, alone, "index.html")
	if !slices.Equal(got.Written, []string{"index.html", "rendering-manifest.json"}) || strings.Contains(page, emptyReport) ||
		strings.Contains(page, listedName) || strings.Count(page, "</script>") != 2 || !strings.Contains(page, `\u003c/script>`) {
		t.Errorf("the page with the report, written %v:\n%s", got.Written, page)
	}
	if again := export("standalone", alone); len(again.Written)+len(again.Removed) != 0 {
		t.Errorf("a second run wrote %v and removed %v", again.Written, again.Removed)
	}

	// a project pinned in a subfolder carries its own report, never the root's
	below := filepath.Join(dir, "sub")
	if err := os.MkdirAll(filepath.Join(below, ".gragas"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeIn(t, below, config.PinFile, readIn(t, dir, config.PinFile))
	writeIn(t, filepath.Join(below, ".gragas"), "report.json", `{"of":"the subfolder"}`)
	top := root
	if root, err = host.Open(below); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(t.TempDir(), "nested")
	export("standalone", nested)
	if page := outFile(t, nested, "index.html"); !strings.Contains(page, "the subfolder") || strings.Contains(page, "package") {
		t.Errorf("the page of a project in a subfolder:\n%s", page)
	}
	root = top

	out := filepath.Join(t.TempDir(), "out")
	framed := export("iframe", out)
	// the release's bundle counts its trials: the page holds them and says
	// nothing is unchecked
	if rows := outFile(t, out, "rows.json"); !strings.Contains(rows, `"rule-trials":[{"id":"base.general.`) || !strings.Contains(rows, `"not-checked":[]`) {
		t.Errorf("the rows of a release with a rule on trial:\n%s", rows)
	}
	if framed.Report {
		t.Error("the answer says the iframe page carries the report")
	}
	if page := outFile(t, out, "index.html"); strings.Contains(page, "package") {
		t.Errorf("the iframe page carries the report:\n%s", page)
	}
	if _, err := os.Stat(filepath.Join(out, "report.json")); err == nil {
		t.Error("the report is beside the iframe page")
	}
	if rows := outFile(t, out, "rows.json"); !strings.Contains(rows, `"released":true`) || !strings.Contains(rows, "base.general.1") {
		t.Errorf("the rows are not the release's:\n%s", rows)
	}
	if !strings.Contains(outFile(t, out, "rulebook/rules.jsonl"), "base.general.1") {
		t.Error("the release's rules are not beside the page")
	}
	if _, err := os.Stat(filepath.Join(out, "rulebook", "bundle.json")); err == nil {
		t.Error("the release's bundle is in the folder")
	}
}
