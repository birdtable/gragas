package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// waiveArgs is a whole waive of go.errors.1, the fixture book's must rule, for
// internal/legacy, with expiry and any more flags.
func waiveArgs(expiry string, more ...string) []string {
	return append([]string{"waive", "go.errors.1", "--path", "internal/legacy", "--reason", "old code, rewritten next quarter",
		"--waiver-owner", "team-a", "--expiry", expiry}, more...)
}

// TestAWaiverIsPlannedThenRecordedOnceEvenForAMustRule: the built binary in a
// project that pins the fixture book, whose one rule is a must rule. waive
// without --apply shows the plan and writes nothing; a request with a field
// missing, an expiry before today, an expiry that is no date and a rule the
// book does not hold are each refused and write nothing; --apply adds the
// skip to the pin, and a second identical waive has nothing to do. A waive
// into a pin laid out by hand keeps every other byte of it. The plan is shown
// at 80 columns.
// Risk: a skip written by a dry run, a waiver of a must rule refused, a
// field or a past expiry let through, the same skip written twice, or a
// pin laid out by hand rewritten.
func TestAWaiverIsPlannedThenRecordedOnceEvenForAMustRule(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""
	dir := projectRepo(t, "gate")
	file := filepath.Join(dir, ".gragas", "pin.json")
	unwritten := func(what string) {
		t.Helper()
		if now := read(t, dir, filepath.Join(".gragas", "pin.json")); now != bookPin {
			t.Fatalf("%s wrote the pin:\n%s", what, now)
		}
	}
	args := waiveArgs("2099-12-31")
	plan := run(t, dir, env, args...)
	ends(t, "waive without --apply", plan, 6, "go.errors.1 waived for internal/legacy", "by hand, citing go.errors.1", ".gragas/pin.json")
	unwritten("a dry run")
	goldenShown(t, "waive-plan-80", scrub(transcript(args, plan), dir))

	for _, tc := range []struct {
		what string
		args []string
		code int
		says string
	}{
		{"no --waiver-owner", []string{"waive", "go.errors.1", "--path", "internal/legacy", "--reason", "r", "--expiry", "2099-12-31", "--apply"}, 2, "--waiver-owner"},
		{"an expiry before today", waiveArgs("2000-01-01", "--apply"), 2, "before today"},
		{"an expiry that is no date", waiveArgs("2099-02-30", "--apply"), 2, "is not a date"},
		{"a path outside the project", []string{"waive", "go.errors.1", "--path", "../elsewhere", "--reason", "r", "--waiver-owner", "o", "--expiry", "2099-12-31", "--apply"}, 2, "is not a path in the project"},
		{"a rule the book does not hold", []string{"waive", "go.nothing.9", "--path", "internal/legacy", "--reason", "r", "--waiver-owner", "o", "--expiry", "2099-12-31", "--apply"}, 5, "go.nothing.9"},
	} {
		ends(t, tc.what, run(t, dir, env, tc.args...), tc.code, tc.says)
		unwritten(tc.what)
	}

	applyArgs := slices.Concat(args, []string{"--apply"})
	applied := run(t, dir, env, applyArgs...)
	ends(t, "waive --apply", applied, 0, "a skip of go.errors.1 is written in the pin")
	goldenShown(t, "waive-apply-80", runMasked(scrub(transcript(applyArgs, applied), dir)))
	written := read(t, dir, filepath.Join(".gragas", "pin.json"))
	for _, want := range []string{`"rule": "go.errors.1"`, `"in": ["internal/legacy"]`, `"reason": "old code, rewritten next quarter"`, `"until": "2099-12-31"`, `"owner": "team-a"`} {
		if !strings.Contains(written, want) {
			t.Errorf("the pin lacks %q:\n%s", want, written)
		}
	}
	ends(t, "a second identical waive", run(t, dir, env, applyArgs...), 0, "nothing to do")
	if again := read(t, dir, filepath.Join(".gragas", "pin.json")); again != written {
		t.Errorf("a second waive left\n%s\nwant\n%s", again, written)
	}

	// a line with no until for the whole project: a waive of the project must
	// not end as though its expiry were kept
	endless := strings.NewReplacer(`"in": ["internal/legacy"], `, "", `"until": "2099-12-31", `, "").Replace(written)
	if err := os.WriteFile(file, []byte(endless), 0o600); err != nil {
		t.Fatal(err)
	}
	ends(t, "a waive over a line with no end", run(t, dir, env, append(slices.Clone(applyArgs), "--path", ".")...), 0,
		"the skip of go.errors.1 on line", "of .gragas/pin.json has no end", "nothing was written")
	if now := read(t, dir, filepath.Join(".gragas", "pin.json")); now != endless {
		t.Errorf("a waive over a line with no end left\n%s\nwant\n%s", now, endless)
	}
	if err := os.WriteFile(file, []byte(written), 0o600); err != nil {
		t.Fatal(err)
	}

	// a space of the team's own: a waive of another path adds its skip, and
	// the space and every other byte stay
	hand := " " + written
	if err := os.WriteFile(file, []byte(hand), 0o600); err != nil {
		t.Fatal(err)
	}
	const last = `"owner": "team-a"}`
	head, tail, found := strings.Cut(hand, last)
	if !found {
		t.Fatalf("the pin holds no skip to add after:\n%s", hand)
	}
	other := append(waiveArgs("2099-12-31", "--apply"), "--path", "internal/other")
	ends(t, "a waive into a pin laid out by hand", run(t, dir, env, other...), 0, "done")
	again := read(t, dir, filepath.Join(".gragas", "pin.json"))
	if !strings.HasPrefix(again, head+last) || !strings.HasSuffix(again, tail) || !strings.Contains(again, `"in": ["internal/other"]`) {
		t.Errorf("a waive into a pin laid out by hand left\n%s\nwant one skip added to\n%s", again, hand)
	}
}

// TestAWaiveNamesPresetAndCheckEndsDoneAfterIt: the built binary in a project
// that holds a placed file of the stand-in's and ends check on 0. A waiver that
// leaves the file as it was ends with no next line. One that changes it ends on
// gragas preset --apply, the plan says so too, and after that line check ends 0.
// Risk: check ends 1 after a waive that told the person nothing was left to do.
func TestAWaiveNamesPresetAndCheckEndsDoneAfterIt(t *testing.T) {
	t.Parallel()
	env, _, _, dir := initOnBuiltRelease(t, harnessAdded, secondLinted, judgedByStandin)
	put(t, dir, map[string]string{
		".github/workflows/gragas.yml": "on:\n  pull_request:\n  merge_group:\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n" +
			"      - run: golangci-lint --config .gragas/presets/golangci-lint/" + presetFile + "\n",
		"internal/legacy/a.go": "package legacy\n",
	})
	if !linterServed(t, dir, env) {
		return
	}
	gitIn(t, dir, env, "add", "--", ".gragas/presets", "internal")
	ends(t, "check after init", run(t, dir, env, "check"), 0, "done")
	const line = "gragas preset --apply"
	waive := func(path string, more ...string) result {
		return run(t, dir, env, append([]string{"waive", "base.errors.1", "--path", path, "--reason", "old code",
			"--waiver-owner", "team-a", "--expiry", "2099-12-31"}, more...)...)
	}

	// the stand-in writes one file for the root's package, which a waiver of a
	// folder below it leaves as it was
	same := waive("internal/legacy", "--apply")
	ends(t, "waive of a folder", same, 0, "is written in the pin")
	if said := same.stdout + same.stderr; strings.Contains(said, "gragas preset") {
		t.Errorf("a waive that changes no placed file names preset:\n%s", said)
	}
	ends(t, "check after it", run(t, dir, env, "check"), 0, "done")

	ends(t, "waive of the project, no yes", waive("."), 6, "what you do next", line)
	ends(t, "waive of the project", waive(".", "--apply"), 0, "is written in the pin", line)
	ends(t, "check before the line", run(t, dir, env, "check"), 1, placedPreset)
	ends(t, line, run(t, dir, env, strings.Fields(line)[1:]...), 0, "written")
	ends(t, "check after the line", run(t, dir, env, "check"), 0, "done")
}
