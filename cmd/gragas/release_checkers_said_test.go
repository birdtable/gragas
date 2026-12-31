package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestASettingNotAppliedToTheChecksIsSaid: validate and release say in one line
// which of the two settings for checker code a rulebook kept in tables gives,
// and say nothing of them where neither is given.
// Risk: an owner sets who may publish checks, and takes it for held.
func TestASettingNotAppliedToTheChecksIsSaid(t *testing.T) {
	t.Parallel()
	const publishers, reviewer = `"checker_publishers": `, `"checker_second_reviewer": `
	for name, c := range map[string]struct {
		set  []string
		says string // "" where nothing is said
	}{
		"neither":                      {},
		"an owner who publishes":       {[]string{publishers}, "the rulebook sets checker_publishers: the checks of"},
		"a second reviewer":            {[]string{reviewer}, "the rulebook sets checker_second_reviewer: the checks of"},
		"a publisher and the reviewer": {[]string{publishers, reviewer}, "the rulebook sets checker_publishers and checker_second_reviewer: the checks of"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, run := lineBook(t)
			for _, key := range c.set {
				edit(t, dir, "rulebook.json", key+"false", key+"true")
			}
			_, said := run("validate")
			if c.says == "" && strings.Contains(said, "the rulebook sets checker_") || !strings.Contains(said, c.says) {
				t.Errorf("gragas validate, want it saying %q\n%s", c.says, said)
			}
		})
	}
}

// TestAListedNameForAPublisherIsNotShown: a publisher that is on the names list
// is refused by validate over checkers.jsonl and by release, which writes
// nothing, and neither shows it.
// Risk: a listed name goes out in a release, or in the words that refuse it.
func TestAListedNameForAPublisherIsNotShown(t *testing.T) {
	t.Parallel()
	lists := testenv.TempDir(t)
	writeIn(t, lists, "names", "zorbquux\n")
	dir, run := lineBookUnder(t, filepath.Join(lists, "names"))
	writeIn(t, dir, "checkers.jsonl", `{"name":"no-loops","tool":"lint","publisher":"zorbquux","licence":"MIT","tests":"testdata"}`+"\n")
	built, out := testenv.TempDir(t), testenv.TempDir(t)
	if err := os.Mkdir(filepath.Join(built, "no-loops"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, built, "no-loops/index.js", noLoopsCode)
	if exit, said := run("validate"); exit == 0 || strings.Contains(said, "zorbquux") || !strings.Contains(said, "checkers.jsonl") {
		t.Errorf("gragas validate: exit %d, want it refused over checkers.jsonl with the name hidden\n%s", exit, said)
	}
	exit, said := run("release", "--releases", out, "--checkers", built, "--apply")
	folders, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if exit == 0 || strings.Contains(said, "zorbquux") || len(folders) != 0 {
		t.Errorf("gragas release: exit %d, %d folders, want it refused with none written and the name hidden\n%s", exit, len(folders), said)
	}
}

// TestALoginForAPublisherIsRefusedAndNotShown: a release whose row holds a login
// where the publisher stands is not taken, no pin is written, and nothing of the
// login is shown.
// Risk: a password written in the wrong place goes out with the refusal.
func TestALoginForAPublisherIsRefusedAndNotShown(t *testing.T) {
	t.Parallel()
	written, version := releaseWithACheck(t)
	edit(t, written, "checkers.jsonl", `"publisher":"me"`, `"publisher":"quuxsam:zq12pw@host.example"`)
	dir, exit, said := initOnRelease(t, filepath.Dir(written), version)
	if _, err := os.Stat(filepath.Join(dir, ".gragas", "pin.json")); exit == 0 || !os.IsNotExist(err) {
		t.Errorf("gragas init --apply: exit %d, the pin's file: %v, want it refused with none written\n%s", exit, err, said)
	}
	if strings.Contains(said, "zq12pw") || strings.Contains(said, "quuxsam") {
		t.Errorf("the refusal shows the login:\n%s", said)
	}
}

// TestAReleaseHoldsTheAnalyzersToTheirRow: the row go-analyzers and the folder
// --go-analyzers names come both or neither, and a release with both is taken by
// a project as it stands.
// Risk: a release ships analyzers its table says nothing of, or one no project
// can take.
func TestAReleaseHoldsTheAnalyzersToTheirRow(t *testing.T) {
	t.Parallel()
	const row = `{"name":"go-analyzers","tool":"lint","publisher":"me","licence":"MIT","tests":"testdata"}` + "\n"
	for name, c := range map[string]struct {
		rows  string
		given bool
		says  string
	}{
		"listed and given":     {rows: row, given: true},
		"listed and not given": {rows: row, says: "no --go-analyzers folder is given"},
		"given and not listed": {given: true, says: "no row of checkers.jsonl is named go-analyzers"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, run := lineBook(t)
			if c.rows != "" {
				writeIn(t, dir, "checkers.jsonl", c.rows)
				checkedBy(t, dir, "go-analyzers")
			}
			code, out := testenv.TempDir(t), testenv.TempDir(t)
			writeIn(t, code, "go.mod", "module house/analyzers\n")
			args := []string{"release", "--releases", out, "--apply"}
			if c.given {
				args = append(args, "--go-analyzers", code)
			}
			exit, said := run(args...)
			folders, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			if c.says != "" {
				if exit == 0 || len(folders) != 0 || !strings.Contains(said, c.says) {
					t.Errorf("gragas release: exit %d, %d folders, want it refused saying %q\n%s", exit, len(folders), c.says, said)
				}
				return
			}
			if exit != 0 || len(folders) != 1 {
				t.Fatalf("gragas release: exit %d, %d folders\n%s", exit, len(folders), said)
			}
			if _, exit, said := initOnRelease(t, out, folders[0].Name()); exit != 0 {
				t.Errorf("gragas init --apply: exit %d\n%s", exit, said)
			}
		})
	}
}
