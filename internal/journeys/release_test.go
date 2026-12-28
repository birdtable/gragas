package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// releaseSum is a digest or a tree sum the release prints: the folder's
// bytes hold the day of the run, so every sum moves with the clock.
var releaseSum = regexp.MustCompile(`(t2|sha256):[0-9a-f]{64}`)

// releaseDay is a date of the run.
var releaseDay = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)

// releaseShown is a release run as its golden holds it: the folder, the
// sums and the day masked. The run may name the folder as it was given or
// with its links followed, which on some systems is another name.
func releaseShown(args []string, r result, dir string) string {
	dirs := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dirs = append(dirs, real)
	}
	s := scrub(shownPaths(transcript(args, r), dirs...), "")
	s = releaseSum.ReplaceAllString(s, "$1:<sum>")
	return releaseDay.ReplaceAllString(s, "<day>")
}

// releasable is the base fixture as a rulebook a release is planned from, in
// the form a release is made from (testdata/releasable): the proof grid the
// fixture's facts hold, the one binding that blocks a key set apart, and no
// rule map, whose parent import is a release this journey does not fetch.
func releasable(t *testing.T) map[string]string {
	t.Helper()
	files := releasableBook(t)
	const layout = "language/go/rules/layout.jsonl"
	if !strings.Contains(files[layout], conflicting) {
		t.Fatalf("%s no longer holds the binding that conflicts", layout)
	}
	files[layout] = strings.Replace(files[layout], conflicting, `"entry":"unused","value":false`, 1)
	data, err := os.ReadFile(filepath.Join(moduleRoot(), "internal", "core", "api", "testdata", "fixture_facts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var b map[string]any
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatalf("read the fixture's facts: %v", err)
	}
	grid, err := json.MarshalIndent(map[string]any{"contract": b["contract"], "cells": b["proof_grid"], "tested_set": b["tested_set"]}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	files["proof/grid.json"] = string(grid) + "\n"
	return files
}

// conflicting is the binding of the base fixture that states a key one other
// rule states another way.
const conflicting = `"entry":"wrapcheck","value":false`

// releasableBook is the base fixture's book: its files that the written form
// keeps as they are, and testdata/releasable in the place of those it writes
// otherwise.
func releasableBook(t *testing.T) map[string]string {
	t.Helper()
	files := fixtureCopy(t, "base")
	maps.DeleteFunc(files, func(name, _ string) bool {
		top, _, _ := strings.Cut(name, "/")
		old := !strings.Contains(name, "/") || top == "core" || top == "language" && strings.Contains(name, "/rules/")
		// a book kept in tables declares a checker by its row of checkers.jsonl
		return top == "rulemap" || old && strings.HasSuffix(name, ".yaml") || name == "checkers/wrapcheck-plugin/checker.yaml"
	})
	maps.Copy(files, folderFiles(t, filepath.Join(moduleRoot(), "internal", "journeys", "testdata", "releasable")))
	return files
}

// ownBuilt is the book's own checker as --checkers holds it, by its path below
// that folder.
const ownBuilt = "wrapcheck-plugin/main.wasm"

// builtCheckers is a --checkers folder with the book's own checker built.
func builtCheckers(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, map[string]string{ownBuilt: "a checker's compiled output\n"})
	return dir
}

// committedBook makes book a repository with everything in it committed: a
// release looks for each checker's tests among the committed files.
func committedBook(t *testing.T, book string) {
	t.Helper()
	env := ruleEnv(t)
	gitIn(t, book, env, "init", "-q")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	commitAll(t, book, env)
}

// withOwnerCheckers adds the rows of the checkers an owner builds: one whose
// folder --checkers holds, and the analyzers, whose source --go-analyzers names.
func withOwnerCheckers(files map[string]string) map[string]string {
	// the book's own row stays, last as its name sorts
	files["checkers.jsonl"] = `{"name":"go-analyzers","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"a_test.go"}` + "\n" +
		`{"name":"sample","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"a_test.go"}` + "\n" + files["checkers.jsonl"]
	files["checkers/go-analyzers/a_test.go"] = "package analyzers\n"
	files["checkers/sample/a_test.go"] = "package sample\n"
	return files
}

// TestAReleaseOfASettledConflictIsRefusedAndWritesNothing: two rules state one
// key differently and a decision names the winner; release --apply ends refused,
// names both rules and what to do, and leaves the releases folder empty. The
// screen is held whole by a golden. Risk: a release no project can make its
// preset from.
func TestAReleaseOfASettledConflictIsRefusedAndWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	book, out := filepath.Join(dir, "book"), filepath.Join(dir, "out")
	files := releasable(t)
	const layout, decisions = "language/go/rules/layout.jsonl", "decisions.jsonl"
	const last = `"cited_bindings":[],"cited_rules":[],"cited_sources":[],"decided_on":"2026-10-20"`
	if strings.Count(files[decisions], last) != 1 {
		t.Fatalf("%s no longer holds the decision to settle the conflict in", decisions)
	}
	files[layout] = releasableBook(t)[layout]
	files[decisions] = strings.Replace(files[decisions], last, strings.Replace(last, `"cited_bindings":[]`, `"cited_bindings":["go.errors.1 golangci-lint wrapcheck"]`, 1), 1)
	put(t, book, files)
	committedBook(t, book)
	checkers := filepath.Join(dir, "checkers")
	put(t, checkers, map[string]string{ownBuilt: "a checker's compiled output\n"})
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	settings, _ := settingsFile(t, settingsText(t, map[string]any{"programs": map[string]string{"git": journeyGit(t)}}))
	refused := []string{"release", "--releases", out, "--checkers", checkers, "--apply"}
	r := run(t, book, map[string]string{"COLUMNS": "80", "GRAGAS_CONFIG": settings}, refused...)
	uitest.Golden(t, "release-refused-80", releaseShown(refused, r, dir))
	// the list wraps, so the words are held without their line breaks
	said := strings.Join(strings.Fields(r.stdout+r.stderr), " ")
	if r.code != 5 {
		t.Fatalf("release --apply: exit %d, want 5, refused\n%s", r.code, said)
	}
	for _, want := range []string{"a settled conflict", "go.errors.1 and go.layout.2", "does not say which of them ships", "or retire one binding"} {
		if !strings.Contains(said, want) {
			t.Errorf("the refusal does not say %q:\n%s", want, said)
		}
	}
	if left, err := os.ReadDir(out); err != nil || len(left) != 0 {
		t.Errorf("the refused release left %d entries (%v), want none", len(left), err)
	}
}

// TestAReleaseIsPlannedThenWrittenAndALaterOneFromItHasNothingToRelease: on
// the base fixture with an owner's package, a checker and the Go analyzers,
// release without --apply shows the plan and writes nothing, with --apply
// writes the folder at its version, and a later release whose previous
// folder is that one has nothing to release. Each run is held whole, exit
// and both streams, by a golden. Risk: the release's screens change shape,
// or a plan writes, with no golden to show it.
func TestAReleaseIsPlannedThenWrittenAndALaterOneFromItHasNothingToRelease(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	book := filepath.Join(dir, "book")
	put(t, book, withOwnerCheckers(releasable(t)))
	// a release looks for each checker's tests among the committed files
	repo := ruleEnv(t)
	gitIn(t, book, repo, "init", "-q")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	commitAll(t, book, repo)
	put(t, filepath.Join(dir, "owner"), map[string]string{
		"rulebook.pkg":              "the owner's package\n",
		"checkers/sample/main.wasm": "a checker's compiled output\n",
		"checkers/" + ownBuilt:      "a checker's compiled output\n",
		"analyzers/analyzers.wasm":  "the Go analyzers' compiled output\n",
	})
	out, later := filepath.Join(dir, "out"), filepath.Join(dir, "later")
	for _, d := range []string{out, later} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The fingerprint is a tree sum taken through git, so the settings name it.
	settings, _ := settingsFile(t, settingsText(t, map[string]any{"programs": map[string]string{"git": journeyGit(t)}}))
	env := map[string]string{"COLUMNS": "80", "GRAGAS_CONFIG": settings}
	plan := []string{"release", "--releases", out,
		"--package", filepath.Join(dir, "owner", "rulebook.pkg"),
		"--checkers", filepath.Join(dir, "owner", "checkers"),
		"--go-analyzers", filepath.Join(dir, "owner", "analyzers")}

	r := run(t, book, env, plan...)
	uitest.Golden(t, "release-plan-80", releaseShown(plan, r, dir))
	if left, err := os.ReadDir(out); err != nil || len(left) != 0 {
		t.Fatalf("after the plan alone, %s holds %d entries (%v); want nothing written", out, len(left), err)
	}

	// A plan for a releases folder that is not there says what --apply would.
	nowhere := slices.Clone(plan)
	nowhere[2] = filepath.Join(dir, "nowhere")
	if r = run(t, book, env, nowhere...); r.code != 5 || !strings.Contains(r.stdout+r.stderr, "does not exist") {
		t.Errorf("a plan for a folder that is not there: exit %d, want it refused\n%s%s", r.code, r.stdout, r.stderr)
	}

	apply := slices.Concat(plan, []string{"--apply"})
	r = run(t, book, env, apply...)
	uitest.Golden(t, "release-apply-80", releaseShown(apply, r, dir))
	if r.code != 0 {
		t.Fatalf("release --apply: exit %d, want done\n%s%s", r.code, r.stdout, r.stderr)
	}
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", out, len(written), err)
	}
	folder := filepath.Join(out, written[0].Name())
	if _, err := os.Stat(filepath.Join(folder, "rulebook.json")); err != nil {
		t.Fatalf("the release folder holds no rulebook.json: %v", err)
	}

	again := []string{"release", "--releases", later, "--previous", folder,
		"--package", filepath.Join(dir, "owner", "rulebook.pkg"),
		"--checkers", filepath.Join(dir, "owner", "checkers"),
		"--go-analyzers", filepath.Join(dir, "owner", "analyzers")}
	r = run(t, book, env, again...)
	uitest.Golden(t, "release-nothing-80", releaseShown(again, r, dir))
	if r.code != 0 || !strings.Contains(r.stdout+r.stderr, "nothing to release") {
		t.Errorf("a release from the folder just written: exit %d, want done with nothing to release\n%s%s", r.code, r.stdout, r.stderr)
	}

	// the same book after a release that also shipped a plugin
	old := filepath.Join(folder, "plugins", "gone", "1.0.0")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, old, map[string]string{"plugin.wasm": "a plugin of the last release\n"})
	if r = run(t, book, env, again...); r.code != 6 || strings.Contains(r.stdout+r.stderr, "nothing to release") || !strings.Contains(r.stdout+r.stderr, "gone 1.0.0 is no longer shipped") {
		t.Errorf("a release where a plugin went: exit %d, want a plan that names it\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// TestAYoungRulebookIsReleasedWithTheReasonsOfItsAbsentHealthNumbers: a book
// with no review-by on any rule is released; the run prints the reason in the
// number's place, and the bundle it writes holds the reason and no value. Risk:
// a rulebook of a week can't be released, or claims a 0 it doesn't have.
func TestAYoungRulebookIsReleasedWithTheReasonsOfItsAbsentHealthNumbers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	book, out := filepath.Join(dir, "book"), filepath.Join(dir, "out")
	files := releasable(t)
	dated := regexp.MustCompile(`"review_by":"[^"]*",`)
	found := 0
	for name, text := range files {
		if name != "history.jsonl" {
			found += len(dated.FindAllString(text, -1))
			files[name] = dated.ReplaceAllString(text, "")
		}
	}
	if found == 0 {
		t.Fatal("the fixture no longer holds a review_by to take out")
	}
	put(t, book, files)
	committedBook(t, book)
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	settings, _ := settingsFile(t, settingsText(t, map[string]any{"programs": map[string]string{"git": journeyGit(t)}}))
	r := run(t, book, map[string]string{"COLUMNS": "120", "GRAGAS_CONFIG": settings}, "release", "--releases", out, "--checkers", builtCheckers(t), "--apply")
	const why = "no live rule has a review-by"
	if r.code != 0 || !strings.Contains(r.stdout+r.stderr, "review-currency: "+why) {
		t.Fatalf("release --apply: exit %d, want 0 with the reason printed\n%s%s", r.code, r.stdout, r.stderr)
	}
	written, err := filepath.Glob(filepath.Join(out, "*", "health.json"))
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds the health files %q (%v), want one", out, written, err)
	}
	data, err := os.ReadFile(written[0])
	if err != nil {
		t.Fatal(err)
	}
	var b struct {
		Numbers []map[string]any `json:"numbers"`
	}
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	if len(b.Numbers) != 7 {
		t.Fatalf("the release holds %d health numbers, want seven", len(b.Numbers))
	}
	if n := b.Numbers[4]; n["name"] != "review-currency" || n["value"] != nil || n["reason"] != why {
		t.Errorf("the release says %v, want review-currency with the reason %q and no value", n, why)
	}
}

// TestAReleaseIsShownWithItsFoldersPathsSlashed: a path under the test's
// folder is held with slashes, whatever the system joins it with, and no
// other backslash changes.
func TestAReleaseIsShownWithItsFoldersPathsSlashed(t *testing.T) {
	t.Parallel()
	got := releaseShown([]string{"release", "--releases", `/work/x1\owner\checker`}, result{stdout: "a \\n stays\n"}, "/work/x1")
	for _, want := range []string{"<repo>/owner/checker", `a \n stays`} {
		if !strings.Contains(got, want) {
			t.Errorf("the shown run lacks %q:\n%s", want, got)
		}
	}
}
