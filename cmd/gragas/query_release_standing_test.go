package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// TestAPinnedReleasesStandingIsWhatStatusSays: in a project pinned to a
// release that holds its bundle and its tables, where the binding's n leaves a
// gap, a query of rule_standing says of every rule what status says.
// Risk: a pass is placed by the binding's position in the bundle, which holds
// no n, and names no row of the release's tables.
func TestAPinnedReleasesStandingIsWhatStatusSays(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{
		// No rule is scoped, so status in the new project names every one.
		"book/rule_scopes.jsonl": "",
		"book/tools.jsonl":       `{"tool_id":"linter","description":"d","hand_written_presets":false}` + "\n",
		"book/bindings.jsonl":    `{"rule_id":"go.a.1","n":3,"tool_id":"linter","target":"source","entry":"k","entry_value":"error","severity":"error","rung":1,"run_point":"edit"}` + "\n",
	})
	grid, err := contract.EncodeGrid(model.ProofGrid{Cells: []model.Cell{{
		// A cell names the binding above by its rule and the digest of what decides it.
		Binding:     "go.a.1#a820e2a17ed51adcbb59f79dc8309c6f381153c42d36420db0c10ce109be906e",
		ToolVersion: "1.0.0", Result: model.TruthPass, Rung: 1, Level: model.RunPair}}})
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{"book/proof/grid.json": string(grid)})

	project, in, copied := pinnedToARelease(t, dir, run, nil)

	var status struct {
		Standings []struct {
			Standing string
			Rules    []struct{ ID string }
		}
	}
	if err := json.Unmarshal([]byte(in(project, "status", "--json")), &status); err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, s := range status.Standings {
		for _, r := range s.Rules {
			said = append(said, r.ID+" "+s.Standing)
		}
	}
	slices.Sort(said)
	var doc struct{ Rows [][]string }
	if err := json.Unmarshal([]byte(in(project, "query", "SELECT rule_id, standing FROM rule_standing ORDER BY rule_id", "--json")), &doc); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range doc.Rows {
		got = append(got, r[0]+" "+r[1])
	}
	if !slices.Contains(said, "go.a.1 enforced") || !slices.Equal(got, said) {
		t.Errorf("the query says %q, status says %q", got, said)
	}
	// A release lists no history.jsonl: the rows are its bundle's history, the
	// lines the rulebook held when it was built.
	var history struct{ Rows [][]any }
	if err := json.Unmarshal([]byte(in(project, "query", "SELECT number, who, plan FROM rule_history ORDER BY number", "--json")), &history); err != nil {
		t.Fatal(err)
	}
	if built := len(strings.Split(strings.TrimSpace(copied["history.jsonl"]), "\n")); built == 0 || len(history.Rows) != built {
		t.Errorf("rule_history has %d rows, the release was built from %d lines", len(history.Rows), built)
	}
}

// pinnedToARelease is a project pinned to a release of dir's book, and the
// files the release was built from. prepare, where it is not nil, runs in the
// rulebook's own repository before the release.
func pinnedToARelease(t *testing.T, dir string, run func(folder string, args ...string) (int, string),
	prepare func(source string, in func(folder string, args ...string) string),
) (string, func(folder string, args ...string) string, map[string]string) {
	t.Helper()
	// The rulebook is released from a repository of its own.
	source := t.TempDir()
	book := filepath.Join(dir, "book")
	copied := map[string]string{}
	if err := fs.WalkDir(os.DirFS(book), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			copied[name] = readIn(t, book, name)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, source, copied)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"add", "-A"}, {"commit", "-qm", "rules"}} {
		configtest.MustGit(t, source, nil, args...)
	}
	in := func(folder string, args ...string) string {
		t.Helper()
		rel, err := filepath.Rel(dir, folder)
		if err != nil {
			t.Fatal(err)
		}
		code, said := run(rel, args...)
		if code != 0 {
			t.Fatalf("gragas %q: exit %d\n%s", args, code, said)
		}
		return said
	}
	if prepare != nil {
		prepare(source, in)
	}
	out := t.TempDir()
	in(source, "release", "--releases", out, "--apply")
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("release wrote %v, %v, want one folder", written, err)
	}
	// A release of this engine holds its bundle alone: the tables are laid
	// beside it before the tag, as a release that holds both forms has them.
	folder := filepath.Join(out, written[0].Name())
	for name, data := range copied {
		if filepath.Ext(name) == ".jsonl" {
			writeFiles(t, folder, map[string]string{name: data})
		}
	}
	in(source, "release", "tag", folder, "--apply")

	project := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "gc.auto", "0"}, {"config", "maintenance.auto", "false"}} {
		configtest.MustGit(t, project, nil, args...)
	}
	in(project, "init", "--kind", "project", "--rulebook", "my-rules", "--from", filepath.ToSlash(source),
		"--version", written[0].Name(), "--parts", "go", "--apply")

	return project, in, copied
}
