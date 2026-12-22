package journeys

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// upgradeDay is a day as the plan prints the date this machine's withdrawn
// list was read on, which the binary's clock gives and no test sets.
var upgradeDay = regexp.MustCompile(`\b20\d\d-\d\d-\d\d\b`)

// replaced is s with old put as with exactly n times, failing the journey if
// s holds old another number of times, so a stand-in that moves is caught.
func replaced(t *testing.T, s, old, with string, n int) string {
	t.Helper()
	if got := strings.Count(s, old); got != n {
		t.Fatalf("the stand-in bundle holds %q %d times, want %d", old, got, n)
	}
	return strings.ReplaceAll(s, old, with)
}

// nextBundle is the parent stand-in moved to release 1.0.0: std.errors.2
// tightened from should to must, and std.errors.3 retired.
func nextBundle(t *testing.T, bundle string) string {
	t.Helper()
	b := replaced(t, bundle, `"version": "0.9.0"`, `"version": "1.0.0"`, 2)
	b = replaced(t, b, "\"Name the operation that failed in the message.\",\n      \"strength\": \"should\",",
		"\"Name the operation that failed in the message.\",\n      \"strength\": \"must\",", 1)
	return replaced(t, b, "\"Wrap an error with the call that failed.\",\n      \"strength\": \"should\",\n      \"status\": \"active\",\n      \"standing\": \"planned\",",
		"\"Wrap an error with the call that failed.\",\n      \"strength\": \"should\",\n      \"status\": \"retired\",\n      \"standing\": \"retired\",", 1)
}

// upgradeRepo is a bare repository on this machine whose tags v0.9.0 and
// v1.0.0 each hold a release of fixture-parent as its publisher keeps one,
// the bundle at the root of the tree and the tag annotated, as parentRepo lays out one. It answers
// the bare repository's path as a pin's source spells it.
func upgradeRepo(t *testing.T, env map[string]string, bundles map[string]string) string {
	t.Helper()
	work := t.TempDir()
	gitIn(t, work, env, "init", "-q")
	gittest.SetConfig(t, work, "gc.auto", "0")
	gittest.SetConfig(t, work, "maintenance.auto", "false")
	for _, v := range []string{"0.9.0", "1.0.0"} {
		write(t, work, "bundle.json", bundles[v])
		// the bytes committed are the bytes hashed, whatever core.autocrlf the
		// machine's git has
		gitIn(t, work, env, "-c", "core.autocrlf=false", "add", "-A")
		gitIn(t, work, env, "-c", "core.autocrlf=false", "commit", "-q", "-m", "release "+v)
		gitIn(t, work, env, "tag", "-a", "-m", "release fixture-parent "+v+"\n\nfingerprint: "+fingerprintOf(t, map[string]string{"bundle.json": bundles[v]}), "v"+v)
	}
	bare := filepath.Join(t.TempDir(), "parent.git")
	gitIn(t, work, env, "clone", "-q", "--bare", work, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	return filepath.ToSlash(bare)
}

// upgradePin is a pin of release v of fixture-parent from source, with the
// content hash sum, or none when sum is "".
func upgradePin(t *testing.T, dir, source, v, sum string) {
	t.Helper()
	write(t, dir, filepath.Join(".gragas", "pin.json"), pinLine(sum, `"format":1,"rulebook":"fixture-parent","source":`+strconv.Quote(source)+`,"tags":["part:go"],"version":`+strconv.Quote(v)))
}

// fetchRelease pins release v, as a person does: a first fetch says the
// content_hash line, and a fetch of the pin with it keeps the copy.
func fetchRelease(t *testing.T, dir, source, v string, env map[string]string) {
	t.Helper()
	upgradePin(t, dir, source, v, "")
	first := run(t, dir, env, "fetch", "--apply")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of release %s names no content_hash line\n%s%s", v, first.stdout, first.stderr)
	}
	upgradePin(t, dir, source, v, m[1])
	ends(t, "fetch --apply of release "+v, run(t, dir, env, "fetch", "--apply"), 0)
}

// upgradeLock is a lock of release v of rulebook, held to the digest of
// bundle, with the fingerprint of the tree that holds only it.
func upgradeLock(t *testing.T, dir, rulebook, v, bundle string) {
	t.Helper()
	sum := sha256.Sum256([]byte(bundle))
	// The canonical line of the record, its members in the order RFC 8785 gives.
	line := `{"commit":"","files":[{"digest":"sha256:` + hex.EncodeToString(sum[:]) + `","path":"bundle.json"}],` +
		`"fingerprint":"` + fingerprintOf(t, map[string]string{"bundle.json": bundle}) + `","format":1,"plugins":[],"release":"` + rulebook + `","tools":[],"version":"` + v + `"}` + "\n"
	write(t, dir, filepath.Join(".gragas", "lock.json"), line)
}

// TestAnUpgradeIsPlannedFromTheCacheAndWritesNothing: the built binary in a
// project of its own repository, over a source whose releases 0.9.0 and
// 1.0.0 are both fetched. With no lock, upgrade is not ready, offering
// init; with the lock at the pin's release it is done, nothing to upgrade.
// With the pin moved to 1.0.0, the plan names the step, the rule tightened
// and the one retired, the waiver that retirement leaves redundant and what
// this machine's withdrawn list says, then ends declined, and no file
// changes. --apply is no flag of it. A lock of a newer release, or of
// another rulebook, is refused, and so is a lock its cached copy does not
// match, naming the fetch. The plan is shown at 80 columns, the day the list
// was read as <today>. Risk: an upgrade that writes, plans from a copy not
// held to the lock, or plans a move back or across rulebooks.
func TestAnUpgradeIsPlannedFromTheCacheAndWritesNothing(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""
	old := parentBundle(t)
	bundles := map[string]string{"0.9.0": old, "1.0.0": nextBundle(t, old)}
	source := upgradeRepo(t, env, bundles)
	dir := projectRepo(t, "gate")
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	fetchRelease(t, dir, source, "0.9.0", env)

	ends(t, "upgrade with no lock", run(t, dir, env, "upgrade"), 4, "not ready", "gragas init")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	ends(t, "upgrade at the pin's release", run(t, dir, env, "upgrade"), 0, "done", "nothing to upgrade")

	fetchRelease(t, dir, source, "1.0.0", env)
	write(t, dir, filepath.Join(".gragas", "waivers.yaml"), "format: 1\nwaivers:\n  - id: w-1\n    rule: std.errors.3\n    path: internal/legacy\n"+
		"    reason: Old code.\n    kind: legacy\n    owner: o\n    expiry: 2099-12-31\n    created: {who: o, when: 2026-01-01}\n    state: active\n")
	before := filesBelow(t, dir)
	args := []string{"upgrade"}
	plan := run(t, dir, env, args...)
	ends(t, "upgrade", plan, 6, "the lock moves from release 0.9.0 to 1.0.0 of fixture-parent: a major release",
		"rule std.errors.2: should to must", "rule std.errors.3: active to retired",
		"waiver w-1 of std.errors.3 for internal/legacy: redundant: std.errors.3 is retired in 1.0.0",
		"release 1.0.0 is not withdrawn", "declined", "nothing was changed", "gragas status")
	for p, body := range filesBelow(t, dir) {
		if before[p] != body {
			t.Fatalf("upgrade changed %s", p)
		}
	}
	goldenShown(t, "upgrade-plan-80", upgradeDay.ReplaceAllString(scrub(transcript(args, plan), dir), "<today>"))
	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--apply"), 2, "--apply")

	for _, tc := range []struct {
		what, rulebook, v, bundle string
		says                      []string
	}{
		{"a lock its copy does not match", "fixture-parent", "0.9.0", bundles["1.0.0"], []string{"refused", "not held to the lock", "gragas fetch --apply"}},
		{"a lock of a newer release", "fixture-parent", "1.1.0", old, []string{"refused", "an upgrade moves a project forward"}},
		{"a lock of another rulebook", "other", "0.9.0", old, []string{"refused", "a switch, not an upgrade"}},
	} {
		upgradeLock(t, dir, tc.rulebook, tc.v, tc.bundle)
		ends(t, tc.what, run(t, dir, env, "upgrade"), 5, tc.says...)
	}
}
