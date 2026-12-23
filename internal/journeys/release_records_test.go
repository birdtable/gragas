package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestAReleaseWritesItsRecordsAsFilesAndMakesNoCommit: in a repository whose
// one commit holds the rulebook, release --apply leaves git log as it was and
// git status shows only files: rulebook.yaml and history.jsonl changed in the
// working tree, the release folder new, and nothing staged. rulebook.yaml
// holds the release's version, and the last line of history.jsonl is the
// release's entry. Risk: the release commits or stages, or writes its
// records nowhere, and the owner has no pull request to land.
func TestAReleaseWritesItsRecordsAsFilesAndMakesNoCommit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	book := filepath.Join(dir, "book")
	put(t, book, withOwnerCheckers(releasable(t)))
	put(t, filepath.Join(dir, "owner"), map[string]string{
		"rulebook.pkg":              "the owner's package\n",
		"checkers/sample/main.wasm": "a checker's compiled output\n",
		"analyzers/analyzers.wasm":  "the Go analyzers' compiled output\n",
	})
	releases := filepath.Join(dir, "releases")
	if err := os.MkdirAll(releases, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	logged := gitIn(t, dir, env, "log", "--format=%H %s")

	r := run(t, book, env, "release", "--releases", releases,
		"--package", filepath.Join(dir, "owner", "rulebook.pkg"),
		"--checkers", filepath.Join(dir, "owner", "checkers"),
		"--go-analyzers", filepath.Join(dir, "owner", "analyzers"), "--apply")
	if r.code != 0 {
		t.Fatalf("release --apply: exit %d, want done\n%s%s", r.code, r.stdout, r.stderr)
	}
	if now := gitIn(t, dir, env, "log", "--format=%H %s"); now != logged {
		t.Errorf("git log after release --apply:\n%s\nwant it unchanged:\n%s", now, logged)
	}
	// a first release writes the identity's own version, so rulebook.yaml
	// changes only where the tested set the grid names is not the one it holds
	status := strings.Split(strings.TrimRight(gitIn(t, dir, env, "status", "--porcelain"), "\n"), "\n")
	slices.Sort(status)
	want := []string{" M book/history.jsonl", "?? releases/"}
	if slices.Contains(status, " M book/rulebook.yaml") {
		want = []string{" M book/history.jsonl", " M book/rulebook.yaml", "?? releases/"}
	}
	if !slices.Equal(status, want) {
		t.Errorf("git status after release --apply:\n%s\nwant only files, nothing staged:\n%s", strings.Join(status, "\n"), strings.Join(want, "\n"))
	}

	written, err := os.ReadDir(releases)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", releases, len(written), err)
	}
	version := written[0].Name()
	identity, err := os.ReadFile(filepath.Join(book, "rulebook.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(identity), "\nversion: "+version+"\n") {
		t.Errorf("rulebook.yaml after the release:\n%s\nwant version %s", identity, version)
	}
	history, err := os.ReadFile(filepath.Join(book, "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(history), "\n"), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, `"kind":"release"`) || !strings.Contains(last, `"entity":"release:`+version+`"`) {
		t.Errorf("the last line of history.jsonl is %s; want the release's entry for %s", last, version)
	}
}
