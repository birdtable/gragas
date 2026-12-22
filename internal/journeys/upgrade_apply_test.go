package journeys

import (
	"encoding/json"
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
		"--version", r.version, "--parts", "base", "--apply"), 0, "done")
	write(t, dir, filepath.Join(".gragas", "waivers.yaml"), waiverOf("base.errors.1"))
	commitAll(t, dir, s.env)
	return dir
}

// projectLock is what these journeys read of a project's lock.
type projectLock struct {
	Version, Fingerprint string
	Files                []struct{ Path, Digest string }
}

func projectLockOf(t *testing.T, dir string) projectLock {
	t.Helper()
	var l projectLock
	if err := json.Unmarshal([]byte(read(t, dir, filepath.Join(".gragas", "lock.json"))), &l); err != nil {
		t.Fatalf("read the lock: %v", err)
	}
	return l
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

// TestAProjectOnABuiltReleaseIsMovedToTheNextByUpgradeApply: a project set up
// by init on a release that gragas release built and release tag tagged is
// moved to the next one. The plan names the rule tightened, the one retired
// and the waiver re-keyed, and writes nothing. With --apply the pin, the lock
// and the waiver are at the next release and the history gains one line,
// and a second upgrade ends done and changes nothing. Risk: an upgrade that moves
// the pin without the lock, loses a waiver, or never reaches its goal.
func TestAProjectOnABuiltReleaseIsMovedToTheNextByUpgradeApply(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	first := source.release(t, "")
	dir := source.initOn(t, first)
	onRelease(t, dir, first)
	source.moveOn(t, "2.0.0")
	next := source.release(t, first.folder)

	before := filesBelow(t, dir)
	ends(t, "upgrade", run(t, dir, env, "upgrade"), 6, "from release "+first.version+" to "+next.version,
		"rule base.targets.1: should to must", "rule base.targets.2: active to retired",
		"base.errors.1 is base.errors.3 in "+next.version, next.fingerprint, "nothing was changed", "gragas upgrade --apply")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("the plan of an upgrade changed the project's files")
	}

	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--apply"), 0, "done")
	onRelease(t, dir, next)
	waivers := read(t, dir, filepath.Join(".gragas", "waivers.yaml"))
	if !strings.Contains(waivers, "rule: base.errors.3\n") || strings.Contains(waivers, "rule: base.errors.1\n") {
		t.Errorf("the waiver was not re-keyed to base.errors.3:\n%s", waivers)
	}
	history := filepath.Join(".gragas", "history.jsonl")
	was, now := before[filepath.Join(dir, history)], read(t, dir, history)
	if was == "" || !strings.HasPrefix(now, was) || strings.Count(now, "\n") != strings.Count(was, "\n")+1 {
		t.Errorf("the history is\n%s\nwant one line added to\n%s", now, was)
	}

	applied := filesBelow(t, dir)
	ends(t, "a second upgrade", run(t, dir, env, "upgrade", "--apply"), 0, "done", "nothing to upgrade")
	if now := filesBelow(t, dir); !maps.Equal(now, applied) {
		t.Error("a second upgrade changed the project's files")
	}
}

// TestAProjectPinnedByHandToASourceTagIsSetUpOnABuiltReleaseByInit: a project
// whose pin was written by hand names a tag that holds the rulebook's source
// and no bundle, with the content hash of that tree, and has no lock. upgrade
// says in one line that the pinned release holds no bundle and that gragas
// init sets the project up. That line, typed as it is, shows the pin it
// replaces and writes nothing; with --apply it leaves the pin and the lock at
// the built release. A pin with another hash is refused and stays, and a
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
	ends(t, "init with no built release", run(t, dir, env, "init", "--apply"), 4, "not ready", "holds no bundle", "--version")
	built := source.release(t, "")
	ends(t, "init on another rulebook", run(t, dir, env, "init", "--rulebook", "elsewhere", "--apply"), 5, "refused", "is a switch")
	ends(t, "init of a rulebook in a project", run(t, dir, env, "init", "--kind", "rulebook"), 4, "already pinned")
	ends(t, "upgrade from a source tag", run(t, dir, env, "upgrade"), 4, "not ready", "1.1.0", "holds no bundle", "gragas init")
	ends(t, "init over a pin of a source tag", run(t, dir, env, "init"), 6, "the pin it replaces: "+built.name+" 1.1.0", built.version, "nothing was changed")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("a plan changed the project's files")
	}
	ends(t, "init --apply over a pin of a source tag", run(t, dir, env, "init", "--apply"), 0, "done")
	onRelease(t, dir, built)
	ends(t, "init in the project set up", run(t, dir, env, "init"), 4, "already pinned")

	other := pinnedAt("t2:" + strings.Repeat("0", 64))
	before = filesBelow(t, other)
	ends(t, "upgrade from another tree", run(t, other, env, "upgrade"), 5, "refused", "hash-mismatch")
	ends(t, "init over a pin of another tree", run(t, other, env, "init", "--apply"), 5, "refused", "hash-mismatch")
	if now := filesBelow(t, other); !maps.Equal(now, before) {
		t.Error("a refused init changed the project's files")
	}
}
