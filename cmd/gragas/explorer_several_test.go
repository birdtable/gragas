package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
)

// pinnedExplorer writes the iframe explorer of the project at dir, with the
// names list at names, "" for none.
func pinnedExplorer(t *testing.T, cfg config.Config, dir, names string) (model.ExplorerExport, string) {
	t.Helper()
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
	out := filepath.Join(testenv.TempDir(t), "out")
	got, err := coreapi.ExplorerExport(t.Context(), w, model.ExplorerRequest{
		Packaging: "iframe", Out: filepath.ToSlash(out), Here: root, Pinned: true, PinFile: config.PinFile,
		NamesFile: names, Engine: "v1.2.3", Run: nextRun(),
	}, coreapi.Releases{Cache: config.ReleasesDir(cfg.CacheDir)}, jsonschema.Embedded(w.Assets, contractSchemas),
		func([]string) (string, error) { return "", nil })
	if err != nil || got.Word != model.Done {
		t.Fatalf("explorer: %v %+v", err, got)
	}
	return got, out
}

// TestTheExplorerOfSeveralRulebooksNamesEachRulesOwn: the page of two
// rulebooks holds the joined rules, a later one's written with its name and a
// shared one once under both, a tag said two ways in both rulebooks' words,
// each release's files under its own folder, and each release's version.
// Risk: one rulebook's rows, files or words stand for both.
func TestTheExplorerOfSeveralRulebooksNamesEachRulesOwn(t *testing.T) {
	t.Parallel()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	for i, from := range froms {
		release := filepath.Join(from, "1.0.0")
		scopes := readIn(t, release, "rule_scopes.jsonl")
		writeIn(t, release, "rule_scopes.jsonl", strings.Replace(scopes, `{"rule_id":"go.server.1","scope_id":"http-servers"}`+"\n", "", 1))
		writeIn(t, release, "changelog.json", `{"contract":"3.3","rulebook":"example","releases":[{"version":"1.0.0","bump":"minor","date":"2026-01-02","entries":[`+
			`{"release":"1.0.0","entity":"rule:go.errors.1","change":"added","sentence":"A rule is added."}]}]}`)
		if i == 1 {
			edit(t, release, "rulebook.json", `"name": "example"`, `"name": "second"`)
			edit(t, release, "code/go/rules/errors.jsonl", "handled or passed on", "never dropped")
			edit(t, release, "tags.jsonl", `"description":"Go","dimension_id":"part"`, `"description":"Go, said otherwise","dimension_id":"part"`)
		}
	}
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
	got, out := pinnedExplorer(t, cfg, dir, "")
	if got.Version != "" || len(got.Releases) != 2 || got.Releases[1] != (model.PageBookRelease{Rulebook: "second", Version: "1.0.0"}) {
		t.Errorf("the releases said: %q %+v", got.Version, got.Releases)
	}
	rows := outFile(t, out, "rows.json")
	for _, want := range []string{
		`"releases":[{"rulebook":"example","version":"1.0.0"},{"rulebook":"second","version":"1.0.0"}]`,
		`{"id":"second:go.errors.1","rulebook":"second"}`,
		`{"id":"go.server.1","rulebook":"example"},{"id":"go.server.1","rulebook":"second"}`,
		`example: Go; second: Go, said otherwise`,
		`"entity":"rule:second:go.errors.1"`,
	} {
		if !strings.Contains(rows, want) {
			t.Errorf("the rows do not hold %s:\n%s", want, rows)
		}
	}
	for _, at := range []string{"rulebook/example/rulebook.json", "rulebook/second/rulebook.json"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(at))); err != nil {
			t.Errorf("%s: %v", at, err)
		}
	}
}

// TestTheExplorerOfOneRulebookNamesNoRulebook: a project on one rulebook has
// the page it had: no rulebooks block in its rows, its files at their own
// paths and the one version.
// Risk: the page of one rulebook changes with the join.
func TestTheExplorerOfOneRulebookNamesNoRulebook(t *testing.T) {
	t.Parallel()
	cfg, dir := projectOfReleases(t, []string{fixtureRelease(t)}, []string{"example"})
	got, out := pinnedExplorer(t, cfg, dir, "")
	if got.Version != "1.0.0" || got.Releases != nil {
		t.Errorf("the release said: %q %+v", got.Version, got.Releases)
	}
	if rows := outFile(t, out, "rows.json"); strings.Contains(rows, `"rule-rulebooks"`) || strings.Contains(rows, `"releases":[`) {
		t.Errorf("the rows of one rulebook name it:\n%s", rows)
	}
	if _, err := os.Stat(filepath.Join(out, "rulebook", "rulebook.json")); err != nil {
		t.Errorf("the release's rulebook.json is not beside the page: %v", err)
	}
}

// TestTheExplorerOfSeveralRulebooksHidesAListedName: a later rulebook whose
// name is listed is hidden in every file written, and its rules' ids are said
// alike in the rows and the documents, so they still join. Risk: a listed name
// published in an id.
func TestTheExplorerOfSeveralRulebooksHidesAListedName(t *testing.T) {
	t.Parallel()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	release := filepath.Join(froms[1], "1.0.0")
	edit(t, release, "rulebook.json", `"name": "example"`, `"name": "`+listedName+`"`)
	edit(t, release, "code/go/rules/errors.jsonl", "handled or passed on", "never dropped")
	writeIn(t, release, "changelog.json", `{"contract":"3.3","rulebook":"example","releases":[{"version":"1.0.0","bump":"minor","date":"2026-01-02","entries":[`+
		`{"release":"1.0.0","entity":"rule:go.errors.1","change":"added","sentence":"A rule is added."}]}]}`)
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", listedName})
	names := filepath.Join(testenv.TempDir(t), "names")
	writeIn(t, filepath.Dir(names), "names", listedName+"\n")
	_, out := pinnedExplorer(t, cfg, dir, names)
	disk := testWorld(t, nil, cfg).Tree
	resolved, err := filepath.EvalSymlinks(out)
	if err != nil {
		t.Fatal(err)
	}
	root, err := disk.Open(resolved)
	if err != nil {
		t.Fatal(err)
	}
	written, err := disk.List(root, "", model.Every)
	if err != nil || len(written) == 0 {
		t.Fatalf("the files written: %d, %v", len(written), err)
	}
	for _, f := range written {
		if strings.Contains(f.Path, listedName) || !f.Dir && strings.Contains(outFile(t, out, f.Path), listedName) {
			t.Errorf("the listed name is in %s", f.Path)
		}
	}
	var page struct {
		Rows      map[string][]map[string]any `json:"rows"`
		Documents model.PageDocuments         `json:"documents"`
	}
	if err := json.Unmarshal([]byte(outFile(t, out, "rows.json")), &page); err != nil {
		t.Fatal(err)
	}
	rules := map[string]bool{}
	for _, r := range page.Rows["rules"] {
		rules[fmt.Sprint(r["id"])] = true
	}
	for _, r := range page.Rows["rule-rulebooks"] {
		if !rules[fmt.Sprint(r["id"])] {
			t.Errorf("rule-rulebooks names %v, which no rules row is", r["id"])
		}
	}
	for _, c := range page.Documents.Changelog {
		for _, e := range c.Entries {
			if id := strings.TrimPrefix(e.Entity, "rule:"); !rules[id] {
				t.Errorf("the changelog of %s names %s, which no rules row is", c.Rulebook, id)
			}
		}
	}
}

// TestTheExplorerOfSeveralRulebooksBlocksNoSideOfASkippedConflict: two
// rulebooks set one key two ways and the pin skips one side: each release's own
// chain has no conflict, so the page marks no binding blocked and lists none.
// Risk: the rule that holds reads as blocked.
func TestTheExplorerOfSeveralRulebooksBlocksNoSideOfASkippedConflict(t *testing.T) {
	t.Parallel()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	bound := func(value string) string {
		return `,"bindings":[{"tool":"linter","target":"source","entry":"returned-error","value":"` + value + `","severity":"error","rung":1,"run_point":"edit"}]}`
	}
	for i, at := range []struct{ file, after, value string }{
		{"code/go/rules/errors.jsonl", `"cons":[]}`, "error"},
		{"code/go/rules/server.jsonl", `"cons":[]}`, "off"},
	} {
		release := filepath.Join(froms[i], "1.0.0")
		edit(t, release, at.file, at.after+"}", at.after+bound(at.value))
		writeIn(t, release, "tools.jsonl", `{"tool_id":"linter","description":"Checks the source of a file.","hand_written_presets":false}`+"\n")
	}
	edit(t, filepath.Join(froms[1], "1.0.0"), "rulebook.json", `"name": "example"`, `"name": "second"`)
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
	edit(t, dir, ".gragas/pin.json", "{", `{"skip": [{"rule": "second:go.server.1", "reason": "ours says the other"}],`)
	_, out := pinnedExplorer(t, cfg, dir, "")
	rows := outFile(t, out, "rows.json")
	if !strings.Contains(rows, `"second:go.server.1"`) || !strings.Contains(rows, "returned-error") {
		t.Fatalf("the rows do not hold both sides:\n%s", rows)
	}
	var page struct {
		Rows map[string][]map[string]any `json:"rows"`
	}
	if err := json.Unmarshal([]byte(rows), &page); err != nil {
		t.Fatal(err)
	}
	for set, held := range page.Rows {
		for _, r := range held {
			if strings.Contains(fmt.Sprint(r), "blocked") || strings.Contains(set, "conflict") {
				t.Errorf("%s holds %v", set, r)
			}
		}
	}
}
