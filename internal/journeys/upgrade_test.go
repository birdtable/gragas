package journeys

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// replaced is s with old put as with exactly n times, failing the journey if
// s holds old another number of times, so a stand-in that moves is caught.
func replaced(t *testing.T, s, old, with string, n int) string {
	t.Helper()
	if got := strings.Count(s, old); got != n {
		t.Fatalf("the stand-in release holds %q %d times, want %d", old, got, n)
	}
	return strings.ReplaceAll(s, old, with)
}

// nextRelease is the parent stand-in moved to release 1.0.0: std.errors.2
// tightened from should to must and std.errors.3 retired.
func nextRelease(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	next := maps.Clone(files)
	next["rulebook.json"] = replaced(t, next["rulebook.json"], "0.9.0", "1.0.0", 1)
	moveRule(t, next, "std.errors.2", `"strength":"should"`, `"strength":"must"`)
	moveRule(t, next, "std.errors.3", `"status":"active"`, `"status":"retired"`)
	return next
}

// moveRule replaces old with with on the one line of files that holds the rule
// id.
func moveRule(t *testing.T, files map[string]string, id, old, with string) {
	t.Helper()
	found := 0
	for name, body := range files {
		lines := strings.Split(body, "\n")
		for i, line := range lines {
			if strings.Contains(line, `"id":"`+id+`"`) {
				lines[i] = replaced(t, line, old, with, 1)
				found++
			}
		}
		files[name] = strings.Join(lines, "\n")
	}
	if found != 1 {
		t.Fatalf("the parent stand-in holds %d lines of %s, want 1", found, id)
	}
}

// waiverOf is a waivers file in gragas's own form with one waiver of rule.
func waiverOf(rule string) string {
	return `{"created":{"when":"2026-01-01","who":"o"},"expiry":"2099-12-31","format":1,"id":"w-1","kind":"legacy","owner":"o","path":"internal/legacy","reason":"Old code.","rule":"` + rule + `","state":"active"}` + "\n"
}

// upgradeRepo is a bare repository on this machine whose tags v0.9.0 and
// v1.0.0 each hold a release of fixture-parent as its publisher keeps one,
// its files at the root of the tree and the tag annotated, as parentRepo lays
// out one. It answers the bare repository's path as a pin's source spells it.
func upgradeRepo(t *testing.T, env map[string]string, releases map[string]map[string]string) string {
	t.Helper()
	work := t.TempDir()
	gitIn(t, work, env, "init", "-q")
	gittest.SetConfig(t, work, "gc.auto", "0")
	gittest.SetConfig(t, work, "maintenance.auto", "false")
	for _, v := range []string{"0.9.0", "1.0.0"} {
		put(t, work, releases[v])
		// the bytes committed are the bytes hashed, whatever core.autocrlf the
		// machine's git has
		gitIn(t, work, env, "-c", "core.autocrlf=false", "add", "-A")
		gitIn(t, work, env, "-c", "core.autocrlf=false", "commit", "-q", "-m", "release "+v)
		gitIn(t, work, env, "tag", "-a", "-m", "release fixture-parent "+v+"\n\nfingerprint: "+fingerprintOf(t, releases[v]), "v"+v)
	}
	bare := filepath.Join(t.TempDir(), "parent.git")
	gitIn(t, work, env, "clone", "-q", "--bare", work, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	return filepath.ToSlash(bare)
}

// upgradePin is a pin of release v of fixture-parent from source.
func upgradePin(t *testing.T, dir, source, v string) {
	t.Helper()
	write(t, dir, filepath.Join(".gragas", "pin.json"), pinLine(`"format":1,"rulebook":"fixture-parent","source":`+strconv.Quote(source)+`,"tags":["part:go"],"version":`+strconv.Quote(v)))
}

// fetchRelease pins release v and fetches, in a project that has a lock: the
// lock's release is brought, and the pin's when it names another.
func fetchRelease(t *testing.T, dir, source, v string, env map[string]string) {
	t.Helper()
	upgradePin(t, dir, source, v)
	ends(t, "fetch --apply of release "+v, run(t, dir, env, "fetch", "--apply"), 0)
}

// upgradeLock is a lock of release v of rulebook, held to the digest of each
// of files, with the fingerprint of the tree that holds only them.
func upgradeLock(t *testing.T, dir, rulebook, v string, files map[string]string) {
	t.Helper()
	listed := make([]string, 0, len(files))
	for _, name := range slices.Sorted(maps.Keys(files)) {
		sum := sha256.Sum256([]byte(files[name]))
		listed = append(listed, `{"digest":"sha256:`+hex.EncodeToString(sum[:])+`","path":`+strconv.Quote(name)+`}`)
	}
	// The canonical line of the record, its members in the order RFC 8785 gives.
	line := `{"commit":"","files":[` + strings.Join(listed, ",") + `],` +
		`"fingerprint":"` + fingerprintOf(t, files) + `","format":4,"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},"package":"","plugins":[],"release":"` + rulebook + `","tools":[],"version":"` + v + `","written":[]}` + "\n"
	write(t, dir, filepath.Join(".gragas", "lock.json"), line)
}

// TestAnUpgradeIsPlannedAndWritesNothingInTheProject: the built binary in a
// project of its own repository with no installed build, over a source with
// releases 0.9.0 and 1.0.0. With no lock, upgrade is not ready, offering
// init. With the lock and the pin at 0.9.0 it fetches and plans 1.0.0, the
// newest, and the pin's own move with it; --to 0.9.0 is nothing to
// upgrade, a release not listed is refused, and an empty --to is a usage
// error. With the pin moved to 1.0.0, the plan names the step, the rule
// tightened and the one retired, and the waiver that retirement leaves
// redundant. Each plan ends declined, naming --apply, and no file changes. A
// --content-hash that the target's tree does not have is refused, and an empty
// one is a usage error. A lock of a newer release than a pin put back, of another rulebook,
// or held to other bytes than the source gives is refused, and a source out of
// reach is not ready. The plans are shown at 80 columns. Risk: an upgrade that
// writes, plans from a copy not held to the lock, or plans a move back or
// across rulebooks.
func TestAnUpgradeIsPlannedAndWritesNothingInTheProject(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""
	old := parentFiles(t)
	releases := map[string]map[string]string{"0.9.0": old, "1.0.0": nextRelease(t, old)}
	source := upgradeRepo(t, env, releases)
	dir := projectRepo(t, "gate")
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	fetchRelease(t, dir, source, "0.9.0", env)
	if err := os.Remove(filepath.Join(dir, ".gragas", "lock.json")); err != nil {
		t.Fatal(err)
	}

	ends(t, "upgrade with no lock", run(t, dir, env, "upgrade"), 4, "not ready", "gragas init")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	unchanged := filesBelow(t, dir)
	newest := run(t, dir, env, "upgrade")
	ends(t, "upgrade with the pin at the lock's release", newest, 6, "release 1.0.0 is the target: the newest the source lists",
		"release 1.0.0 is held to fingerprint", "moves from release 0.9.0 to 1.0.0", "nothing was changed")
	goldenShown(t, "upgrade-newest-80", scrub(transcript([]string{"upgrade"}, newest), dir))
	toLocked := []string{"upgrade", "--to", "0.9.0"}
	locked := run(t, dir, env, toLocked...)
	ends(t, "upgrade to the lock's release", locked, 0, "done", "nothing to upgrade", "the source lists release 1.0.0")
	goldenShown(t, "upgrade-to-locked-80", scrub(transcript(toLocked, locked), dir))
	ends(t, "upgrade to a release not listed", run(t, dir, env, "upgrade", "--to", "2.0.0"), 5, "refused", "lists no release 2.0.0", "as 1.0.0")
	ends(t, "upgrade to no release", run(t, dir, env, "upgrade", "--to", ""), 2, "--to is empty")
	if now := filesBelow(t, dir); !maps.Equal(now, unchanged) {
		t.Fatal("an upgrade to a release the pin does not name changed the project's files")
	}

	fetchRelease(t, dir, source, "1.0.0", env)
	write(t, dir, filepath.Join(".gragas", "waivers.jsonl"), waiverOf("std.errors.3"))
	before := filesBelow(t, dir)
	args := []string{"upgrade"}
	plan := run(t, dir, env, args...)
	ends(t, "upgrade", plan, 6, "the lock moves from release 0.9.0 to 1.0.0 of fixture-parent: a major release",
		"rule std.errors.2: should to must", "rule std.errors.3: active to retired",
		"waiver w-1 of std.errors.3 for internal/legacy: redundant, and closed: std.errors.3 is retired in 1.0.0",
		"release 1.0.0 is not withdrawn", "declined", "nothing was changed", "gragas upgrade --content-hash")
	for p, body := range filesBelow(t, dir) {
		if before[p] != body {
			t.Fatalf("upgrade changed %s", p)
		}
	}
	goldenShown(t, "upgrade-plan-80", scrub(transcript(args, plan), dir))
	// --fresh off a terminal: its plan, the yes no flag gives, and no file changed
	asked := []string{"upgrade", "--fresh"}
	freshPlan := run(t, dir, env, asked...)
	ends(t, "upgrade --fresh", freshPlan, 6, "nothing was changed: --fresh replaces a file only after a yes at a terminal")
	goldenShown(t, "upgrade-fresh-plan-80", scrub(transcript(asked, freshPlan), dir))
	if !maps.Equal(filesBelow(t, dir), before) {
		t.Fatal("upgrade --fresh changed the project's files")
	}
	// 0.9.0, where no count the plan says of the rules is 1
	initArgs := []string{"init", "--kind", "project", "--rulebook", "fixture-parent", "--from", source, "--version", "0.9.0", "--parts", "std", "--fresh"}
	fresh := newFolder(t)
	empty := filesBelow(t, fresh)
	initPlan := run(t, fresh, env, initArgs...)
	ends(t, "init --fresh", initPlan, 6, "nothing was changed: --fresh replaces a file only after a yes at a terminal")
	goldenShown(t, "init-fresh-plan-80", joinedSource(strings.ReplaceAll(scrub(transcript(initArgs, initPlan), fresh), source, "<source>")))
	if !maps.Equal(filesBelow(t, fresh), empty) {
		t.Fatal("init --fresh changed the folder's files")
	}
	otherHash := []string{"upgrade", "--content-hash", "t2:" + strings.Repeat("0", 64), "--publisher", "acme"}
	held := run(t, dir, env, otherHash...)
	ends(t, "upgrade with a hash the target does not have", held, 5, "refused", "hash-mismatch", "maintainer of fixture-parent")
	// the hash is the fixture's own and moves with it, so the golden says where it stands
	target := fingerprintOf(t, releases["1.0.0"])
	shown := strings.ReplaceAll(scrub(transcript(otherHash, held), dir), target, "t2:<sum>")
	goldenShown(t, "upgrade-other-hash-80", maskedSource(shown))
	ends(t, "upgrade with an empty hash", run(t, dir, env, "upgrade", "--content-hash", ""), 2, "--content-hash is empty")

	for _, tc := range []struct {
		what, rulebook, v string
		files             map[string]string
		says              []string
	}{
		{"a lock its copy does not match", "fixture-parent", "0.9.0", releases["1.0.0"], []string{"refused", "hash-mismatch", "put .gragas/lock.json back as it was committed"}},
		{"a lock of a newer release", "fixture-parent", "1.1.0", old, []string{"refused", "an upgrade moves a project forward"}},
		{"a lock of another rulebook", "other", "0.9.0", old, []string{"refused", "a switch, not an upgrade"}},
	} {
		upgradeLock(t, dir, tc.rulebook, tc.v, tc.files)
		ends(t, tc.what, run(t, dir, env, "upgrade"), 5, tc.says...)
	}

	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	if err := os.Rename(filepath.FromSlash(source), filepath.FromSlash(source)+".gone"); err != nil {
		t.Fatal(err)
	}
	ends(t, "upgrade with the source out of reach", run(t, dir, env, "upgrade"), 4, "not ready", "and run gragas upgrade again")
}

// otherHashSource is the sentence of a refused hash from its source on. The
// source is a folder of this run, cut or whole by the length of its path, so
// each break from there to the sentence's end can move with the machine.
var otherHashSource = regexp.MustCompile(`release 1\.0\.0 of\s+\S+\s+has\s+t2:<sum>:\s+it\s+is\s+not\s+the\s+release`)

// maskedSource puts the golden's lines for that sentence.
func maskedSource(shown string) string {
	return otherHashSource.ReplaceAllString(shown, "release 1.0.0 of\n  <source> has\n  t2:<sum>: it is not\n  the release")
}

// The sentence reads the same whatever the length of the run's folder left of
// each line.
func TestTheSourceOfARefusedHashIsShownAlikeAtAnyLength(t *testing.T) {
	t.Parallel()
	const want = "release 1.0.0 of\n  <source> has\n  t2:<sum>: it is not\n  the release that was meant"
	for name, shown := range map[string]string{
		"a long path":  "release 1.0.0 of\n  a/long/folder/of/this/run/source has\n  t2:<sum>: it is not\n  the release that was meant",
		"a short path": "release 1.0.0 of\n  t/s has t2:<sum>: it is\n  not the release that was meant",
	} {
		if got := maskedSource(shown); got != want {
			t.Errorf("%s:\n%s", name, got)
		}
	}
}
