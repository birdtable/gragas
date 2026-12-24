package journeys

import (
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// initOn sets a new project up on release r, with one waiver of
// base.errors.1, and commits it.
func (s builtSource) initOn(t *testing.T, r builtRelease) string {
	t.Helper()
	dir := newFolder(t)
	ends(t, "init on release "+r.version, run(t, dir, s.env, "init", "--kind", "project", "--rulebook", r.name, "--from", s.bare,
		"--version", r.version, "--parts", "base", "--publisher", "alex", "--apply"), 0, "done")
	write(t, dir, filepath.Join(".gragas", "waivers.jsonl"), waiverOf("base.errors.1"))
	commitAll(t, dir, s.env)
	return dir
}

// onRelease fails the journey unless the pin and the lock of the project in
// dir both name release r at its fingerprint.
func onRelease(t *testing.T, dir string, r builtRelease) {
	t.Helper()
	pin := read(t, dir, filepath.Join(".gragas", "pin.json"))
	if !strings.Contains(pin, `"version":"`+r.version+`"`) || !strings.Contains(pin, r.fingerprint) {
		t.Errorf("the pin is\n%s\nwant release %s at %s", pin, r.version, r.fingerprint)
	}
	l := projectLockOf(t, dir)
	if l.Version != r.version || l.Fingerprint != r.fingerprint || len(l.Files) != len(r.files) {
		t.Errorf("the lock holds release %s at %s with %d files; want %s at %s with %d", l.Version, l.Fingerprint, len(l.Files), r.version, r.fingerprint, len(r.files))
	}
}

// verifyBound has the book's next release ask for the task verify where the
// last one asked for the task gate (taskBound). moveOn commits it.
func verifyBound(t *testing.T, s builtSource) {
	t.Helper()
	const (
		errs = "core/base/rules/errors.jsonl"
		grid = "proof/grid.json"
	)
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), `"entry":"gate"`, `"entry":"verify"`, 1))
	write(t, s.book, grid, replaced(t, read(t, s.book, grid), "base.errors.1/task/gate", "base.errors.1/task/verify", 1))
}

// checked runs check in the project in dir and fails the journey unless it
// ends done and changes no file.
func checked(t *testing.T, dir string, env map[string]string, when string) {
	t.Helper()
	before := filesBelow(t, dir)
	ends(t, "check "+when, run(t, dir, env, "check"), 0, "done")
	now := filesBelow(t, dir)
	// check writes how far the rules are held, in a file git ignores
	holds := filepath.Join(dir, ".gragas", "holds.json")
	delete(before, holds)
	delete(now, holds)
	if !maps.Equal(now, before) {
		t.Errorf("check %s changed the project's files", when)
	}
}

// TestAProjectOnABuiltReleaseIsMovedToTheNextByUpgradeApply: a project set up
// by init on a release that gragas release built and release tag tagged is
// moved to the next one. The plan names the rule tightened, the one retired,
// the one replaced and the waiver it closes, with the replacing id, and writes
// nothing. With --apply the pin and the lock are at the next release, the
// waiver is closed and kept, and the history gains one line, and a second
// upgrade ends done and changes nothing. check ends done on both releases, and
// between them it finds what only the next one asks for: the Taskfile that
// held the first release's rule breaks the replacing one. Risk: an upgrade
// that moves the pin without the lock, carries a waiver to another rule, never
// reaches its goal, or leaves a project that check can't read or still judges
// by the release before.
func TestAProjectOnABuiltReleaseIsMovedToTheNextByUpgradeApply(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	taskBound(t, source)
	judgedAlone(t, source)
	commitAll(t, source.book, env)
	first := source.release(t, "")
	dir := source.initOn(t, first)
	onRelease(t, dir, first)
	write(t, dir, "Taskfile.yml", gateTaskfile)
	checked(t, dir, env, "after init")
	verifyBound(t, source)
	source.moveOn(t, "2.0.0")
	next := source.release(t, first.folder)

	before := filesBelow(t, dir)
	ends(t, "upgrade", run(t, dir, env, "upgrade"), 6, "from release "+first.version+" to "+next.version,
		"rule base.targets.1: should to must", "rule base.targets.2: active to retired",
		"rule base.errors.1: replaced by base.errors.3", "rule base.errors.3: added",
		"redundant, and closed: base.errors.1 is replaced by base.errors.3 in "+next.version,
		next.fingerprint, "nothing was changed", "gragas upgrade --apply")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("the plan of an upgrade changed the project's files")
	}

	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--apply"), 0, "done")
	onRelease(t, dir, next)
	waivers := read(t, dir, filepath.Join(".gragas", "waivers.jsonl"))
	if !strings.Contains(waivers, `"rule":"base.errors.1"`) || !strings.Contains(waivers, `"state":"closed"`) || strings.Contains(waivers, `base.errors.3`) {
		t.Errorf("the waiver of the replaced rule was not closed as it stood:\n%s", waivers)
	}
	history := filepath.Join(".gragas", "history.jsonl")
	was, now := before[filepath.Join(dir, history)], read(t, dir, history)
	if was == "" || !strings.HasPrefix(now, was) || strings.Count(now, "\n") != strings.Count(was, "\n")+1 {
		t.Errorf("the history is\n%s\nwant one line added to\n%s", now, was)
	}

	ends(t, "check of what the next release asks for", run(t, dir, env, "check"), 1, "findings", "tool-config", "base.errors.3", "verify")
	write(t, dir, "Taskfile.yml", gateTaskfile+"  verify: {cmds: [echo]}\n")
	checked(t, dir, env, "after upgrade --apply")

	applied := filesBelow(t, dir)
	ends(t, "a second upgrade", run(t, dir, env, "upgrade", "--apply"), 0, "done", "nothing to upgrade")
	if now := filesBelow(t, dir); !maps.Equal(now, applied) {
		t.Error("a second upgrade changed the project's files")
	}
}

// TestAProjectPinnedByHandToASourceTagIsSetUpOnABuiltReleaseByInit: a project
// whose pin was written by hand names a tag that holds the rulebook's source
// and no bundle, with the content hash of that tree, and has no lock. upgrade
// says in one line that the pinned release was not made with gragas release and that gragas
// init sets the project up. That line, typed as it is, shows the pin it
// replaces and writes nothing; with --apply it is refused until --publisher
// names who publishes the release's check, and then leaves the pin and the
// lock at the built release. A pin with another hash is refused and stays, and a
// project that is set up is already pinned. Risk: the projects there are
// today are told to run a command that then refuses their pin.
func TestAProjectPinnedByHandToASourceTagIsSetUpOnABuiltReleaseByInit(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	gitIn(t, source.book, env, "tag", "-a", "-m", "the source at 1.1.0", "v1.1.0")
	gitIn(t, source.bare, env, "fetch", "-q", source.book, "refs/tags/v1.1.0:refs/tags/v1.1.0")
	tree := fingerprintOf(t, releasable(t))
	pinnedAt := func(sum string) string {
		dir := newFolder(t)
		put(t, dir, map[string]string{".gragas/pin.json": pinLine(sum, `"format":1,"rulebook":"fixture-base","source":`+strconv.Quote(source.bare)+
			`,"tags":["part:base"],"version":"1.1.0"`)})
		commitAll(t, dir, env)
		return dir
	}

	dir := pinnedAt(tree)
	before := filesBelow(t, dir)
	ends(t, "init with no built release", run(t, dir, env, "init", "--apply"), 4, "not ready", "was not made with gragas release", "--version")
	built := source.release(t, "")
	ends(t, "init on another rulebook", run(t, dir, env, "init", "--rulebook", "elsewhere", "--apply"), 5, "refused", "is a switch")
	ends(t, "init of a rulebook in a project", run(t, dir, env, "init", "--kind", "rulebook"), 4, "already pinned")
	ends(t, "upgrade from a source tag", run(t, dir, env, "upgrade"), 4, "not ready", "1.1.0", "was not made with gragas release", "gragas init")
	ends(t, "init over a pin of a source tag", run(t, dir, env, "init"), 6, "the pin it replaces: "+built.name+" 1.1.0", built.version, "nothing was changed",
		"alex", "--publisher alex")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("a plan changed the project's files")
	}
	ends(t, "init --apply with no yes to the publisher", run(t, dir, env, "init", "--apply"), 5, "refused", "alex", "--publisher alex")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("a refused init changed the project's files")
	}
	ends(t, "init --apply over a pin of a source tag", run(t, dir, env, "init", "--apply", "--publisher", "alex"), 0, "done")
	onRelease(t, dir, built)
	if pin := read(t, dir, filepath.Join(".gragas", "pin.json")); !strings.Contains(pin, `"publishers":["alex"]`) {
		t.Errorf("the pin names no yes to alex:\n%s", pin)
	}
	ends(t, "init in the project set up", run(t, dir, env, "init"), 4, "already pinned")

	other := pinnedAt("t2:" + strings.Repeat("0", 64))
	before = filesBelow(t, other)
	ends(t, "upgrade from another tree", run(t, other, env, "upgrade"), 5, "refused", "hash-mismatch")
	ends(t, "init over a pin of another tree", run(t, other, env, "init", "--apply"), 5, "refused", "hash-mismatch")
	if now := filesBelow(t, other); !maps.Equal(now, before) {
		t.Error("a refused init changed the project's files")
	}
}
