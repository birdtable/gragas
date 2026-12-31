package journeys

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// TestTheListOfRulesIsAGolden: the list a person reads below a pin, and the
// refusal of --since on its own, and a check that ends on a kind --fail-on names
// and refuses a word that is no kind. Risk: a rule said with no state, or a
// comparison asked for that is left unsaid.
func TestTheListOfRulesIsAGolden(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		args []string
		code int
	}{
		{"check-list-80", []string{"check", "--list"}, 0},
		{"check-since-alone-80", []string{"check", "--since", "HEAD"}, 2},
		{"check-fail-on-80", []string{"check", "--fail-on", "no-build-installed"}, 1},
		{"check-fail-on-no-kind-80", []string{"check", "--fail-on", "warnings"}, 2},
	} {
		env := ruleEnv(t)
		env["COLUMNS"] = "80"
		dir := projectRepo(t, "gate")
		holdTiers(t, dir, "gate")
		if c.name == "check-fail-on-80" { // a release that is not fetched, which check only lists
			releasePin(t, dir, "https://example.test/example.git")
			lockExample(t, dir)
		}
		r := run(t, dir, env, c.args...)
		if r.code != c.code {
			t.Errorf("%s: exit %d, want %d\n%s%s", c.name, r.code, c.code, r.stdout, r.stderr)
		}
		screen := fmt.Sprintf("$ gragas %s\n--- stdout\n%s--- stderr\n%s", strings.Join(c.args, " "), r.stdout, r.stderr)
		uitest.Golden(t, c.name, scrub(screen, dir))
	}
}

// TestCheckListSinceSaysTheRulesThatStandOtherwise: the built binary over a
// project of a fetched release, committed. Risk: a rule left out on a branch
// that the list since the ref does not show, or a ref that can't be read
// ending on a shorter list.
func TestCheckListSinceSaysTheRulesThatStandOtherwise(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "200"
	shortFolders(t, env)
	source := releaseRepo(t, env)
	dir := projectRepo(t, "gate")
	holdTiers(t, dir, "gate")
	releasePin(t, dir, source)
	lockExample(t, dir)
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)

	// the list ends as the check of the same files does, whatever that finds
	plain := run(t, dir, env, "check").code
	ends(t, "since an unchanged commit", run(t, dir, env, "check", "--list", "--since", "HEAD"), plain,
		"no rule stands otherwise than at HEAD", "a change in a tool's own config alone is not in this list")

	// every rule that applies is one row, so the rows add up to the holds file
	full := run(t, dir, env, "check", "--list", "--json")
	var rows struct{ Rules []struct{ State string } }
	var holds struct {
		Holds struct {
			Held, Half, Reader int
			Open               []struct{ Rule string }
		}
	}
	if err := json.Unmarshal([]byte(full.stdout), &rows); err != nil {
		t.Fatalf("the whole list under --json: %v\n%s%s", err, full.stdout, full.stderr)
	}
	if err := json.Unmarshal([]byte(read(t, dir, filepath.Join(".gragas", "holds.json"))), &holds); err != nil {
		t.Fatal(err)
	}
	applying := 0
	for _, r := range rows.Rules {
		if r.State != "left_out" && r.State != "not_taken" {
			applying++
		}
	}
	c := holds.Holds
	if sum := c.Held + c.Half + c.Reader + len(c.Open); sum == 0 || applying != sum {
		t.Errorf("%d rows apply and the holds file counts %d:\n%s", applying, sum, full.stdout)
	}

	pin := read(t, dir, filepath.Join(".gragas", "pin.json"))
	write(t, dir, filepath.Join(".gragas", "pin.json"), strings.TrimSuffix(pin, "}\n")+`,"skip":[{"rule":"go.errors.1","reason":"r"}]}`+"\n")
	plain = run(t, dir, env, "check").code
	ends(t, "since a commit that took the rule", run(t, dir, env, "check", "--list", "--since", "HEAD"), plain,
		"go.errors.1 (must, active): left out", "taken, now left out", "was no skip line")

	// --json is the same list as a document of the contract
	got := run(t, dir, env, "check", "--list", "--since", "HEAD", "--json")
	var doc struct {
		Contract string
		Since    *struct{ Ref, Commit string }
		Rules    []struct {
			Rule, From, State string
			Was               *struct{ Taken string }
		}
	}
	if err := json.Unmarshal([]byte(got.stdout), &doc); err != nil {
		t.Fatalf("the list under --json: %v\n%s%s", err, got.stdout, got.stderr)
	}
	if got.code != plain || doc.Since == nil || doc.Since.Ref != "HEAD" || len(doc.Since.Commit) < 40 || len(doc.Rules) != 1 || doc.Rules[0].Rule != "go.errors.1" ||
		doc.Rules[0].From == "" || doc.Rules[0].State != "left_out" || doc.Rules[0].Was == nil || doc.Rules[0].Was.Taken != "yes" {
		t.Errorf("exit %d, want %d and go.errors.1 left out, taken at HEAD:\n%s", got.code, plain, got.stdout)
	}

	ends(t, "since a ref that is not there", run(t, dir, env, "check", "--list", "--since", "no-such-ref"), 4,
		"not ready", "no-such-ref")
}

// TestARefWhoseReleaseIsNotHeldSaysHowToBringIt: a commit locked at release
// 0.9.0, never fetched here, under a tree moved to 1.0.0. The list since it is
// not ready, names the release and prints no list; what it advises, followed,
// brings the list. A commit with no lock is not ready with no advice. Risk: a
// shorter list, or advice that brings nothing.
func TestARefWhoseReleaseIsNotHeldSaysHowToBringIt(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "200"
	shortFolders(t, env)
	old := parentFiles(t)
	source := upgradeRepo(t, env, map[string]map[string]string{"0.9.0": old, "1.0.0": nextRelease(t, old)})
	dir := projectRepo(t, "gate")
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	pinned := func(v string) {
		write(t, dir, filepath.Join(".gragas", "pin.json"), onePin(`"name":"fixture-parent","source":`+strconv.Quote(source)+`,"version":`+strconv.Quote(v), `"part:std"`))
	}
	pinned("0.9.0")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "tag", "unlocked")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	commitAll(t, dir, env)
	gitIn(t, dir, env, "tag", "old")
	upgradeLock(t, dir, "fixture-parent", "1.0.0", nextRelease(t, old))
	pinned("1.0.0")
	ends(t, "fetch --apply of release 1.0.0", run(t, dir, env, "fetch", "--apply"), 0)

	list := []string{"check", "--list", "--since", "old"}
	ends(t, "since a release not held", run(t, dir, env, list...), 4, "not ready",
		"release 0.9.0 of fixture-parent, which the lock at old names, is not in the releases cache",
		"open old in a folder of its own with git worktree add, and run gragas fetch --apply there")

	folder := filepath.Join(testenv.TempDir(t), "old")
	gitIn(t, dir, env, "worktree", "add", "-q", folder, "old")
	ends(t, "the advised fetch", run(t, folder, env, "fetch", "--apply"), 0)
	ends(t, "the list after the advised fetch", run(t, dir, env, list...), run(t, dir, env, "check").code,
		"std.errors.2 (must, active)", "should, now must", "std.errors.3 (should, active): gone; was taken")

	ends(t, "since a commit with no lock", run(t, dir, env, "check", "--list", "--since", "unlocked"), 4,
		"not ready", "no lock beside the pin")
}

// TestStatusAfterACheckSaysTheRequiredRulesThatCantFail: check writes the
// counts and the built binary's status shows them, at both widths; a record
// without them says they were not counted. Risk: numbers the check writes and
// status does not show, or a record with none read as none that can't fail.
func TestStatusAfterACheckSaysTheRequiredRulesThatCantFail(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	shortFolders(t, env)
	source := releaseRepo(t, env)
	dir := projectRepo(t, "gate")
	holdTiers(t, dir, "gate")
	releasePin(t, dir, source)
	lockExample(t, dir)
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
	run(t, dir, env, "check")
	shown := func(name, width string) {
		env["COLUMNS"] = width
		r := run(t, dir, env, "status")
		if r.code != 0 {
			t.Fatalf("%s: exit %d\n%s%s", name, r.code, r.stdout, r.stderr)
		}
		_, rules, _ := strings.Cut(r.stdout, "\nRules\n")
		uitest.Golden(t, name, scrub(rules, dir))
	}
	shown("status-required-80", "80")
	shown("status-required-40", "40")

	held := filepath.Join(".gragas", "holds.json")
	var record map[string]any
	if err := json.Unmarshal([]byte(read(t, dir, held)), &record); err != nil {
		t.Fatal(err)
	}
	counts, _ := record["holds"].(map[string]any)
	if counts["required"] == nil {
		t.Fatalf("the check wrote no required rules: %v", record["holds"])
	}
	delete(counts, "required")
	without, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, held, string(without)+"\n")
	shown("status-uncounted-80", "80")
}
