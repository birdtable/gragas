package journeys

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// createdOn is the day the binary records a waiver as made on, which its clock
// gives and no test sets: a day of this century before 2090, so the expiry,
// 2099-12-31, is kept.
var createdOn = regexp.MustCompile(`\b20[0-8]\d-\d{2}-\d{2}\b`)

// waiveArgs is a whole waive of go.errors.1, the fixture book's must rule, for
// internal/legacy, with expiry and any more flags.
func waiveArgs(expiry string, more ...string) []string {
	return append([]string{"waive", "go.errors.1", "--path", "internal/legacy", "--reason", "old code, rewritten next quarter",
		"--waiver-kind", "planned-fix", "--waiver-owner", "team-a", "--expiry", expiry}, more...)
}

// TestAWaiverIsPlannedThenRecordedOnceEvenForAMustRule: the built binary in a
// project that pins the fixture book, whose one rule is a must rule. waive
// without --apply shows the plan and writes nothing; a request with a field
// missing, an expiry before today, an expiry that is no date and a rule the
// book does not hold are each refused and write nothing; --apply records the
// waiver as w-1, created by the command today, and a second identical waive
// has nothing to do. A waive into a file laid out by hand
// is refused and writes nothing. The plan is shown at 80 columns, today's date as <today>.
// Risk: a waiver written by a dry run, a waiver of a must rule refused, a
// field or a past expiry let through, the same waiver recorded twice, or a
// file laid out by hand rewritten.
func TestAWaiverIsPlannedThenRecordedOnceEvenForAMustRule(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""
	dir := projectRepo(t, "gate")
	file := filepath.Join(dir, ".gragas", "waivers.yaml")
	unwritten := func(what string) {
		t.Helper()
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("%s wrote the waivers file (%v)", what, err)
		}
	}
	args := waiveArgs("2099-12-31", "--ticket", "TEAM-12")
	plan := run(t, dir, env, args...)
	ends(t, "waive without --apply", plan, 6, "waiver w-1", "go.errors.1 waived for internal/legacy", "no plugin of this release gives the text", ".gragas/waivers.yaml")
	unwritten("a dry run")
	goldenShown(t, "waive-plan-80", createdOn.ReplaceAllString(scrub(transcript(args, plan), dir), "<today>"))

	for _, tc := range []struct {
		what string
		args []string
		code int
		says string
	}{
		{"no --waiver-owner", []string{"waive", "go.errors.1", "--path", "internal/legacy", "--reason", "r", "--waiver-kind", "legacy", "--expiry", "2099-12-31", "--apply"}, 2, "--waiver-owner"},
		{"an expiry before today", waiveArgs("2000-01-01", "--apply"), 2, "before today"},
		{"an expiry that is no date", waiveArgs("2099-02-30", "--apply"), 2, "is not a date"},
		{"a kind outside the four", append(waiveArgs("2099-12-31", "--apply"), "--waiver-kind", "whatever"), 2, "is not one of"},
		{"a path outside the project", []string{"waive", "go.errors.1", "--path", "../elsewhere", "--reason", "r", "--waiver-kind", "legacy", "--waiver-owner", "o", "--expiry", "2099-12-31", "--apply"}, 2, "is not a path in the project"},
		{"a rule the book does not hold", []string{"waive", "go.nothing.9", "--path", "internal/legacy", "--reason", "r", "--waiver-kind", "legacy", "--waiver-owner", "o", "--expiry", "2099-12-31", "--apply"}, 5, "go.nothing.9"},
	} {
		ends(t, tc.what, run(t, dir, env, tc.args...), tc.code, tc.says)
		unwritten(tc.what)
	}

	applyArgs := slices.Concat(args, []string{"--apply"})
	applied := run(t, dir, env, applyArgs...)
	ends(t, "waive --apply", applied, 0, "waiver w-1 is recorded for go.errors.1")
	goldenShown(t, "waive-apply-80", runMasked(createdOn.ReplaceAllString(scrub(transcript(applyArgs, applied), dir), "<today>")))
	written, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"id: w-1", "rule: go.errors.1", "path: internal/legacy", "kind: planned-fix", "ticket: TEAM-12", "2099-12-31", "gragas waive", "state: active"} {
		if !strings.Contains(string(written), want) {
			t.Errorf("the waivers file lacks %q:\n%s", want, written)
		}
	}
	if !createdOn.Match(written) {
		t.Errorf("the waivers file names no day it was made on:\n%s", written)
	}
	ends(t, "a second identical waive", run(t, dir, env, applyArgs...), 0, "nothing to do")
	if again, _ := os.ReadFile(file); string(again) != string(written) {
		t.Errorf("a second waive left\n%s\nwant\n%s", again, written)
	}

	// a comment of the team's own: a waive of another path is refused, since
	// it would write the file whole, and the file is as it was
	hand := append([]byte("# kept by hand\n"), written...)
	if err := os.WriteFile(file, hand, 0o600); err != nil {
		t.Fatal(err)
	}
	other := append(waiveArgs("2099-12-31", "--apply"), "--path", "internal/other")
	ends(t, "a waive into a file laid out by hand", run(t, dir, env, other...), 5, "not in gragas's own form from line 1")
	if again, _ := os.ReadFile(file); string(again) != string(hand) {
		t.Errorf("a refused waive left\n%s\nwant\n%s", again, hand)
	}
}
