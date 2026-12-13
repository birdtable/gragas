package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

const withdrawReason = "a rule that refuses good code"

// TestAWithdrawnReleaseIsWrittenOnceAndWarnsTheProjectThatPinsIt: the built
// binary in a rulebook that tagged v1.0.0. A dry run of withdraw plans the
// entry and writes nothing; --apply with no --confirm, and a release with no
// tag, write nothing; --apply --confirm writes withdrawn.yaml, and a second
// run has nothing to do. A project that pins 1.0.0 of the rulebook's bare
// clone then fetches with a warning naming the reason and the commit it read
// the list at, and keeps the release in its state file.
// Risk: a withdrawal written unconfirmed, written twice, or never heard of by
// a project that pins the release.
func TestAWithdrawnReleaseIsWrittenOnceAndWarnsTheProjectThatPinsIt(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	book := t.TempDir()
	gitIn(t, book, env, "init", "-q")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	for name, body := range projectBook() {
		p := filepath.Join(book, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, book, filepath.FromSlash(name), body)
	}
	commitAll(t, book, env)
	gitIn(t, book, env, "tag", "v1.0.0")
	list := filepath.Join(book, "withdrawn.yaml")
	unwritten := func(what string) {
		t.Helper()
		if _, err := os.Stat(list); !os.IsNotExist(err) {
			t.Fatalf("%s wrote withdrawn.yaml (%v)", what, err)
		}
	}

	args := []string{"withdraw", "1.0.0", "--reason", withdrawReason}
	ends(t, "withdraw without --apply", run(t, book, env, args...), 6, "release 1.0.0", "withdrawn.yaml")
	unwritten("a dry run")
	ends(t, "withdraw --apply with no --confirm", run(t, book, env, append(args, "--apply")...), 6, "--confirm did not name the release 1.0.0")
	unwritten("an apply with no --confirm")
	ends(t, "withdraw of a release with no tag", run(t, book, env, "withdraw", "2.0.0", "--reason", withdrawReason, "--apply", "--confirm", "2.0.0"), 5, "no tag v2.0.0")
	unwritten("a withdraw of a release with no tag")
	ends(t, "withdraw --apply --confirm", run(t, book, env, append(args, "--apply", "--confirm", "1.0.0")...), 0, "release 1.0.0 is withdrawn")
	written, err := os.ReadFile(list)
	if err != nil || !strings.Contains(string(written), "release: 1.0.0") || !strings.Contains(string(written), withdrawReason) {
		t.Fatalf("withdrawn.yaml = %q, %v; want 1.0.0 and its reason", written, err)
	}
	ends(t, "a second withdraw", run(t, book, env, append(args, "--apply", "--confirm", "1.0.0")...), 0, "nothing to do")
	if again, _ := os.ReadFile(list); string(again) != string(written) {
		t.Errorf("a second withdraw left %q; want %q", again, written)
	}

	commitAll(t, book, env)
	bare := filepath.Join(t.TempDir(), "book.git")
	gitIn(t, book, env, "clone", "-q", "--bare", book, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	source := filepath.ToSlash(bare)
	dir := projectRepo(t, "gate")
	releasePin(t, dir, source, "")
	first := run(t, dir, env, "fetch", "--apply")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of a first pin names no content_hash line\n%s%s", first.stdout, first.stderr)
	}
	releasePin(t, dir, source, m[1])
	ends(t, "fetch --apply of a withdrawn release", run(t, dir, env, "fetch", "--apply"), 0,
		"warning: release 1.0.0 of example is withdrawn", withdrawReason, "withdrawn list as of ")
	state, err := os.ReadFile(filepath.Join(dir, ".gragas", "state.yaml"))
	if err != nil || !strings.Contains(string(state), "1.0.0") {
		t.Fatalf("the state file = %q, %v; want 1.0.0 kept withdrawn", state, err)
	}
}
