package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// TestAReleaseWritesItsRecordsAsFilesAndMakesNoCommit: in a repository whose
// one commit holds the rulebook, release --apply leaves git log as it was and
// git status shows only files: rulebook.json and history.jsonl changed in the
// working tree, and nothing staged. rulebook.json
// holds the release's version, and the last line of history.jsonl is the
// release's entry. Risk: the release commits or stages, or writes its
// records nowhere, and the owner has no pull request to land.
func TestAReleaseWritesItsRecordsAsFilesAndMakesNoCommit(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	book := filepath.Join(dir, "book")
	// the rulebook in rulebook/, its built checkers in checkers/ at the top
	files := map[string]string{}
	for name, body := range withOwnerCheckers(releasable(t)) {
		if !strings.HasPrefix(name, "checkers/go-analyzers/") && !strings.HasPrefix(name, "checkers/sample/") && !strings.HasPrefix(name, "checkers/wrapcheck-plugin/") {
			name = "rulebook/" + name
		}
		files[name] = body
	}
	put(t, book, files)
	put(t, filepath.Join(dir, "owner"), map[string]string{
		"rulebook.pkg":              "the owner's package\n",
		"checkers/sample/main.wasm": "a checker's compiled output\n",
		"checkers/" + ownBuilt:      "a checker's compiled output\n",
		"analyzers/analyzers.wasm":  "the Go analyzers' compiled output\n",
	})
	releases := filepath.Join(dir, "releases")
	if err := os.MkdirAll(releases, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, book, env, "init", "-q")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	commitAll(t, book, env)
	logged := gitIn(t, book, env, "log", "--format=%H %s")

	r := run(t, book, env, "release", "--releases", releases,
		"--package", filepath.Join(dir, "owner", "rulebook.pkg"),
		"--checkers", filepath.Join(dir, "owner", "checkers"),
		"--go-analyzers", filepath.Join(dir, "owner", "analyzers"), "--apply")
	if r.code != 0 {
		t.Fatalf("release --apply: exit %d, want done\n%s%s", r.code, r.stdout, r.stderr)
	}
	if now := gitIn(t, book, env, "log", "--format=%H %s"); now != logged {
		t.Errorf("git log after release --apply:\n%s\nwant it unchanged:\n%s", now, logged)
	}
	// a first release writes the identity's own version, so rulebook.json
	// changes only where the tested set the grid names is not the one it holds
	status := strings.Split(strings.TrimRight(gitIn(t, book, env, "status", "--porcelain"), "\n"), "\n")
	slices.Sort(status)
	want := []string{" M rulebook/history.jsonl"}
	if slices.Contains(status, " M rulebook/rulebook.json") {
		want = []string{" M rulebook/history.jsonl", " M rulebook/rulebook.json"}
	}
	if !slices.Equal(status, want) {
		t.Errorf("git status after release --apply:\n%s\nwant only files, nothing staged:\n%s", strings.Join(status, "\n"), strings.Join(want, "\n"))
	}

	written, err := os.ReadDir(releases)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", releases, len(written), err)
	}
	version := written[0].Name()
	identity, err := os.ReadFile(filepath.Join(book, "rulebook", "rulebook.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(identity), declaring(version)) {
		t.Errorf("rulebook.json after the release:\n%s\nwant version %s", identity, version)
	}
	history, err := os.ReadFile(filepath.Join(book, "rulebook", "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(history), "\n"), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, `"kind":"release"`) || !strings.Contains(last, `"entity":"release:`+version+`"`) {
		t.Errorf("the last line of history.jsonl is %s; want the release's entry for %s", last, version)
	}
}
