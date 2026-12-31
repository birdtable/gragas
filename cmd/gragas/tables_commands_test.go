package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// tablesProject is a repository whose rulebook init wrote as tables, with one
// rule, and a commit, which check holds HEAD's history against.
func tablesProject(t *testing.T) (config.Config, string, func(...string) (int, string), func()) {
	t.Helper()
	cfg := lockConfig(t)
	// The state folder is trusted only where no other account may write.
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	cfg.BaseRef = "base"
	dir := testenv.TempDir(t)
	run := func(args ...string) (int, string) {
		t.Helper()
		_, code, said := loadsOf(t, cfg, dir, args...)
		return code, said
	}
	commit := func() {
		t.Helper()
		for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "state", "--allow-empty"}, {"branch", "-f", "base"}} {
			configtest.MustGit(t, dir, nil, args...)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"commit", "-qm", "start", "--allow-empty"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	for _, args := range [][]string{
		{"init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"},
		{"rule", "new", "--concern", "base.general", "--statement", "Say why.", "--strength", "must", "--apply"},
	} {
		if code, said := run(args...); code != 0 {
			t.Fatalf("gragas %v: exit %d\n%s", args, code, said)
		}
	}
	return cfg, dir, run, commit
}

// TestEveryCommandRunsOverARulebookKeptAsTables: with no rulebook.yaml
// anywhere, each command that reads a rulebook reads the tables, check at its
// base and its head too.
// Risk: a command still looks for rulebook.yaml and is lost after the move.
func TestEveryCommandRunsOverARulebookKeptAsTables(t *testing.T) {
	t.Parallel()
	_, _, run, commit := tablesProject(t)
	commit()
	releases := testenv.TempDir(t)
	for _, args := range [][]string{
		{"validate"}, {"check"}, {"explain", "base.general.1"}, {"coverage"}, {"tools"}, {"preset"}, {"fetch"},
		{"release", "--releases", releases},
		{"withdraw", "v1.0.0", "--reason", "wrong"}, {"archive", "globex"}, {"status"}, {"baseline"}, {"prove"},
		{"waive", "base.general.1", "--reason", "later"}, {"explain", "--project"}, {"check", "--project"}, {"upgrade"},
		{"rule", "edit", "base.general.1", "--statement", "Say why not."},
		{"tags", "add", "language:go"},
	} {
		code, said := run(args...)
		t.Logf("gragas %v: exit %d\n%s", args, code, said)
		if strings.Contains(said, "rulebook.yaml") {
			t.Errorf("gragas %v: exit %d, and it speaks of rulebook.yaml\n%s", args, code, said)
		}
	}
	for _, args := range [][]string{{"validate"}, {"check"}, {"explain", "base.general.1"}, {"coverage"}} {
		if code, said := run(args...); code != 0 {
			t.Errorf("gragas %v: exit %d\n%s", args, code, said)
		}
	}
}

// TestARulebookInBothFormsIsRefused: tables and a rulebook.yaml at one depth
// are never half read.
// Risk: one command judges the tables and another the old files.
func TestARulebookInBothFormsIsRefused(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	commit()
	if err := os.WriteFile(filepath.Join(dir, "rulebook.yaml"), []byte("never read\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"validate"}, {"explain", "base.general.1"}, {"coverage"}, {"check"}, {"rule", "edit", "base.general.1", "--statement", "Say why not."}} {
		if code, said := run(args...); code == 0 || !strings.Contains(said, "both forms") {
			t.Errorf("gragas %v: exit %d, want a refusal that names both forms\n%s", args, code, said)
		}
	}
}

// TestTheShallowerOfTwoFormsIsTheRulebook: a rulebook.yaml kept deeper than
// the tables is a fixture, as a deeper second rulebook.yaml is.
// Risk: a repository with a YAML fixture cannot move to tables.
func TestTheShallowerOfTwoFormsIsTheRulebook(t *testing.T) {
	t.Parallel()
	_, dir, run, _ := tablesProject(t)
	if err := os.MkdirAll(filepath.Join(dir, "fixture"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture", "rulebook.yaml"), []byte("never read: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ran := func(when string) {
		t.Helper()
		for _, args := range [][]string{{"validate"}, {"explain", "base.general.1"}} {
			if code, said := run(args...); code != 0 {
				t.Errorf("gragas %v with %s: exit %d\n%s", args, when, code, said)
			}
		}
	}
	ran("one deeper fixture")
	writeIn(t, dir, "other/rulebook.yaml", "never read: [\n")
	ran("two deeper old-form fixtures")
	// The other way round: the old form is the shallower, two table books below.
	rows := readIn(t, dir, "rulebook.json")
	writeIn(t, dir, "fixture/rulebook.json", rows)
	writeIn(t, dir, "other/rulebook.json", rows)
	for _, name := range []string{"rulebook.json", "fixture/rulebook.yaml", "other/rulebook.yaml"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	writeIn(t, dir, "rulebook.yaml", "never read: [\n")
	if _, said := run("validate"); strings.Contains(said, "keep one") {
		t.Errorf("two deeper table fixtures stop the old form above them:\n%s", said)
	}
}

// TestCheckOverAMoveOfForm: a base in the old form under a head in tables
// compares nothing and says so, without reading the old files; the other way
// round is refused, committed or not yet out of HEAD.
// Risk: the change that moves a project over cannot land, or a move back
// passes with nothing compared.
func TestCheckOverAMoveOfForm(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	old := filepath.Join(dir, "rulebook.yaml")
	tables := filepath.Join(dir, "rulebook.json")
	kept, err := os.ReadFile(tables)
	if err != nil {
		t.Fatal(err)
	}
	move := func(from, to string, data []byte) {
		t.Helper()
		if err := os.Remove(from); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	move(tables, old, []byte("never read: [\n"))
	commit()
	move(old, tables, kept)
	configtest.MustGit(t, dir, nil, "add", "-A")
	configtest.MustGit(t, dir, nil, "commit", "-qm", "move")
	if code, said := run("check"); code != 0 || !strings.Contains(said, "in the old form, so nothing is compared with it") {
		t.Errorf("check over a move to tables: exit %d\n%s", code, said)
	}
	commit()
	move(tables, old, []byte("never read\n"))
	configtest.MustGit(t, dir, nil, "add", "-A")
	configtest.MustGit(t, dir, nil, "commit", "-qm", "back")
	if code, said := run("check"); code == 0 || !strings.Contains(said, "remove rulebook.yaml") {
		t.Errorf("check over a move back to the old form: exit %d, want a refusal\n%s", code, said)
	}
	// The folder holds tables again, and HEAD still does not: the gate's own refusal.
	move(old, tables, kept)
	if code, said := run("check"); code == 0 || !strings.Contains(said, "holds it in the old form") {
		t.Errorf("check over a HEAD in the old form: exit %d, want a refusal\n%s", code, said)
	}
}

// TestTablesAreHeldToIDsLockAndTheProseLint: ids.lock stays beside the
// tables, and rule text is held to the lint and to the terms, in validate and
// in check.
// Risk: the move to tables drops the two checks the store's keys do not make.
func TestTablesAreHeldToIDsLockAndTheProseLint(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	data := readIn(t, dir, "rules.jsonl")
	for name, body := range map[string]string{
		"rules.jsonl": strings.Replace(data, "Say why.", "We say {nowhere} why.", 1),
		"ids.lock":    "base.general.1\nbase.general.9\n",
	} {
		writeIn(t, dir, name, body)
	}
	commit()
	for _, command := range []string{"validate", "check"} {
		code, said := run(command)
		for _, want := range []string{"base.general.9 was issued and is gone", "says we or our", "the term {nowhere} is not defined", ruleRows + ":1"} {
			if code == 0 || !strings.Contains(said, want) {
				t.Errorf("gragas %s: exit %d, want %q\n%s", command, code, want, said)
			}
		}
	}
}

// TestANewRulebookCanMakeItsFirstRelease: the rulebook init wrote, with one
// rule and nothing typed into its tables, releases.
// Risk: every new rulebook is refused at its first release for a fact init
// left out.
func TestANewRulebookCanMakeItsFirstRelease(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	commit()
	releases := testenv.TempDir(t)
	code, said := run("release", "--releases", releases, "--apply")
	if code != 0 {
		t.Fatalf("release --apply: exit %d\n%s", code, said)
	}
	if got := readIn(t, dir, "rulebook.json"); !strings.Contains(got, `"min_engine": "0.13.0"`) {
		t.Errorf("rulebook.json after the release: %s", got)
	}
}

// TestAReleaseOfARulebookWithNoMinEngineSaysSo: a rulebook whose row leaves
// min_engine out is refused, dry and applied, naming the field and the file to
// set it in, and no folder is written.
// Risk: the release fails on the bundle's schema, which names neither.
func TestAReleaseOfARulebookWithNoMinEngineSaysSo(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	row := readIn(t, dir, "rulebook.json")
	without := regexp.MustCompile(`\n *"min_engine": "[0-9.]+",`).ReplaceAllString(row, "")
	if without == row {
		t.Fatalf("init's row names no min_engine to leave out: %s", row)
	}
	writeIn(t, dir, "rulebook.json", without)
	commit()
	releases := testenv.TempDir(t)
	for _, args := range [][]string{{"release", "--releases", releases}, {"release", "--releases", releases, "--apply"}} {
		code, said := run(args...)
		flat := strings.Join(strings.Fields(said), " ")
		for _, want := range []string{"not ready", "names no min_engine, the oldest gragas that reads it", `"min_engine":"0.13.0" or later`, "rulebook.json"} {
			if code != 4 || !strings.Contains(flat, want) {
				t.Errorf("gragas %v: exit %d, want 4 and %q\n%s", args, code, want, said)
			}
		}
	}
	if got, err := os.ReadDir(releases); err != nil || len(got) != 0 {
		t.Errorf("%s holds %d entries (%v); want nothing written", releases, len(got), err)
	}
}

// TestAReleaseFromTablesKeepsTheAdaptersItWasTestedOn: the release reads the
// tested adapters from rulebook.json, ships them, writes its records and keeps
// them there, so the next release reads the same set.
// Risk: the folder is written and the records are not, or the set is lost.
func TestAReleaseFromTablesKeepsTheAdaptersItWasTestedOn(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	// in its canonical place, the keys in their order
	edit(t, dir, "rulebook.json", `  "trial_releases":`, `  "tested_adapters": [
    {
      "name": "lint-adapter",
      "version": "2.0.0"
    }
  ],
  "trial_releases":`)
	commit()
	releases := testenv.TempDir(t)
	code, said := run("release", "--releases", releases, "--apply")
	if code != 0 {
		t.Fatalf("release --apply: exit %d\n%s", code, said)
	}
	if got := readIn(t, dir, "rulebook.json"); !strings.Contains(got, "lint-adapter") {
		t.Errorf("rulebook.json after the release lost the tested adapter:\n%s", got)
	}
	shipped, err := filepath.Glob(filepath.Join(releases, "*", "rulebook.json"))
	if err != nil || len(shipped) != 1 {
		t.Fatalf("the releases hold %q (%v), want one rulebook.json", shipped, err)
	}
	data, err := os.ReadFile(shipped[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "lint-adapter") {
		t.Errorf("the release does not ship the tested adapter:\n%s", data)
	}
}

// TestCheckNamesARulePastItsZeroByDate: a must rule still planned after the
// date its row gives is a finding over the tables.
// Risk: the date is read by nothing, and an overdue rule passes check.
func TestCheckNamesARulePastItsZeroByDate(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	line := readIn(t, dir, "rules.jsonl")
	const overdue = "its zero-by 2026-01-01 has passed"
	active := strings.Replace(line, `"status":"proposed"`, `"status":"active"`, 1)
	for _, c := range []struct {
		row  string
		want bool
	}{
		{active, false},
		{strings.Replace(active, "}\n", `,"zero_by":"2026-01-01"}`+"\n", 1), true},
	} {
		writeIn(t, dir, "rules.jsonl", c.row)
		commit()
		if _, said := run("check"); strings.Contains(said, overdue) != c.want {
			t.Errorf("check over %s says the date passed = %v, want %v\n%s", c.row, !c.want, c.want, said)
		}
	}
}

// TestTheRuleCommandsChangeTheRulebooksOwnTables: with the tables in
// rulebook/, rule new, edit and retire read and write them there, run from the
// repository's root or from inside the folder.
// Risk: from the root they take the folder they run in for the rulebook, give
// a number a rule already has and leave a second set of tables behind.
func TestTheRuleCommandsChangeTheRulebooksOwnTables(t *testing.T) {
	t.Parallel()
	cfg, dir, _, _ := tablesProject(t)
	book := filepath.Join(dir, "rulebook")
	if err := os.Mkdir(book, 0o755); err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil || len(names) == 0 {
		t.Fatalf("the new rulebook's tables: %v, %v", names, err)
	}
	names = append(names, filepath.Join(dir, "rulebook.json"))
	for _, name := range names {
		if err := os.Rename(name, filepath.Join(book, filepath.Base(name))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(filepath.Join(dir, "core"), filepath.Join(book, "core")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		from, made string
		args       []string
	}{
		{dir, "base.general.2", []string{"rule", "new", "--concern", "base.general", "--statement", "Name it.", "--strength", "may", "--apply"}},
		{book, "base.general.3", []string{"rule", "new", "--concern", "base.general", "--statement", "Test it.", "--strength", "may", "--apply"}},
		{dir, "Say why it is so.", []string{"rule", "edit", "base.general.1", "--statement", "Say why it is so.", "--apply"}},
		{book, "Name it well.", []string{"rule", "edit", "base.general.2", "--statement", "Name it well.", "--apply"}},
		{dir, `"retired"`, []string{"rule", "retire", "base.general.3", "--apply"}},
	} {
		_, code, said := loadsOf(t, cfg, c.from, c.args...)
		rules := readIn(t, book, "rules.jsonl")
		if code != 0 || !strings.Contains(rules, c.made) {
			t.Errorf("gragas %v in %s: exit %d, want rulebook/'s rule lines to hold %s\n%s\n%s", c.args, c.from, code, c.made, rules, said)
		}
	}
	for _, name := range []string{"core", "history.jsonl", "rulebook.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s beside rulebook/: %v, want none", name, err)
		}
	}
}
