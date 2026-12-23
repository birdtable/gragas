package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	dir := t.TempDir()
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
		if args[0] == "init" {
			firstRuleFile(t, dir)
		}
	}
	return cfg, dir, run, commit
}

// firstRuleFile adds the empty rule file of the part that `init` makes, which
// `rule new` needs to know the part's layer.
func firstRuleFile(t *testing.T, dir string) {
	t.Helper()
	writeFiles(t, dir, map[string]string{"core/base/rules/general.jsonl": ""})
}

// TestEveryCommandRunsOverARulebookKeptAsTables: with no rulebook.yaml
// anywhere, each command that reads a rulebook reads the tables, check at its
// base and its head too.
// Risk: a command still looks for rulebook.yaml and is lost after the move.
func TestEveryCommandRunsOverARulebookKeptAsTables(t *testing.T) {
	t.Parallel()
	_, _, run, commit := tablesProject(t)
	commit()
	releases := t.TempDir()
	for _, args := range [][]string{
		{"validate"}, {"check"}, {"explain", "base.general.1"}, {"coverage"}, {"tools"}, {"preset"}, {"fetch"},
		{"release", "--releases", releases},
		{"withdraw", "v1.0.0", "--reason", "wrong"}, {"status"}, {"baseline"}, {"prove"},
		{"waive", "base.general.1", "--reason", "later"}, {"explain", "--project"}, {"check", "--project"}, {"upgrade"},
		{"rule", "edit", "base.general.1", "--statement", "Say why not."},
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
	rows := readIn(t, dir, "rulebook.jsonl")
	writeIn(t, dir, "fixture/rulebook.jsonl", rows)
	writeIn(t, dir, "other/rulebook.jsonl", rows)
	for _, name := range []string{"rulebook.jsonl", "fixture/rulebook.yaml", "other/rulebook.yaml"} {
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
// round is refused.
// Risk: the change that moves a project over cannot land, or a move back
// passes with nothing compared.
func TestCheckOverAMoveOfForm(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	old := filepath.Join(dir, "rulebook.yaml")
	tables := filepath.Join(dir, "rulebook.jsonl")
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
	if code, said := run("check"); code == 0 || !strings.Contains(said, "holds it in the old form") {
		t.Errorf("check over a move back to the old form: exit %d, want a refusal\n%s", code, said)
	}
}

// TestTablesAreHeldToIDsLockAndTheProseLint: ids.lock stays beside the
// tables, and rule text is held to the lint and to the terms, in validate and
// in check.
// Risk: the move to tables drops the two checks the store's keys do not make.
func TestTablesAreHeldToIDsLockAndTheProseLint(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	rules := filepath.Join(dir, "rules.jsonl")
	data, err := os.ReadFile(rules)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"rules.jsonl": strings.Replace(string(data), "Say why.", "We say {nowhere} why.", 1),
		"ids.lock":    "base.general.1\nbase.general.9\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commit()
	for _, command := range []string{"validate", "check"} {
		code, said := run(command)
		for _, want := range []string{"base.general.9 was issued and is gone", "says we or our", "the term {nowhere} is not defined", "rules.jsonl:1"} {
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
	releases := t.TempDir()
	code, said := run("release", "--releases", releases, "--apply")
	if code != 0 {
		t.Fatalf("release --apply: exit %d\n%s", code, said)
	}
	if got := readIn(t, dir, "rulebook.jsonl"); !strings.Contains(got, `"min_engine":"0.6.0"`) {
		t.Errorf("rulebook.jsonl after the release: %s", got)
	}
}

// TestAReleaseOfARulebookWithNoMinEngineSaysSo: a rulebook whose row leaves
// min_engine out is refused, dry and applied, naming the field and the file to
// set it in, and no folder is written.
// Risk: the release fails on the bundle's schema, which names neither.
func TestAReleaseOfARulebookWithNoMinEngineSaysSo(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	row := readIn(t, dir, "rulebook.jsonl")
	without := strings.Replace(row, `"min_engine":"0.6.0",`, "", 1)
	if without == row {
		t.Fatalf("init's row names no min_engine to leave out: %s", row)
	}
	writeIn(t, dir, "rulebook.jsonl", without)
	commit()
	releases := t.TempDir()
	for _, args := range [][]string{{"release", "--releases", releases}, {"release", "--releases", releases, "--apply"}} {
		code, said := run(args...)
		flat := strings.Join(strings.Fields(said), " ")
		for _, want := range []string{"not ready", "names no min_engine, the oldest gragas that reads it", `"min_engine":"0.6.0" or later`, "rulebook.jsonl"} {
			if code != 4 || !strings.Contains(flat, want) {
				t.Errorf("gragas %v: exit %d, want 4 and %q\n%s", args, code, want, said)
			}
		}
	}
	if got, err := os.ReadDir(releases); err != nil || len(got) != 0 {
		t.Errorf("%s holds %d entries (%v); want nothing written", releases, len(got), err)
	}
}

// TestAReleaseFromTablesKeepsTheAdaptersItWasTestedOn:the release reads the
// tested adapters from their table, ships them, writes its records and leaves
// the table as it was, so the next release reads the same set.
// Risk: the folder is written and the records are not, or the set is lost.
func TestAReleaseFromTablesKeepsTheAdaptersItWasTestedOn(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	const row = `{"name":"lint-adapter","version":"2.0.0"}` + "\n"
	writeIn(t, dir, "tested_adapters.jsonl", row)
	// a release names the oldest engine that reads it: said here if init did not
	if id := readIn(t, dir, "rulebook.jsonl"); !strings.Contains(id, `"min_engine"`) {
		writeIn(t, dir, "rulebook.jsonl", strings.Replace(id, "{", `{"min_engine":"0.1.0",`, 1))
	}
	commit()
	releases := t.TempDir()
	code, said := run("release", "--releases", releases, "--apply")
	if code != 0 {
		t.Fatalf("release --apply: exit %d\n%s", code, said)
	}
	if got := readIn(t, dir, "tested_adapters.jsonl"); got != row {
		t.Errorf("tested_adapters.jsonl after the release:\n%swant\n%s", got, row)
	}
	bundles, err := filepath.Glob(filepath.Join(releases, "*", "bundle.json"))
	if err != nil || len(bundles) != 1 {
		t.Fatalf("the bundles written are %q (%v), want one", bundles, err)
	}
	data, err := os.ReadFile(bundles[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "lint-adapter") {
		t.Errorf("the bundle does not ship the tested adapter:\n%s", data)
	}
}

// TestCheckNamesARulePastItsZeroByDate: a must rule still planned after the
// date its row gives is a finding over the tables.
// Risk: the date is read by nothing, and an overdue rule passes check.
func TestCheckNamesARulePastItsZeroByDate(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	at := filepath.Join(dir, "rules.jsonl")
	line, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	const overdue = "its zero-by 2026-01-01 has passed"
	active := strings.Replace(string(line), `"status":"proposed"`, `"status":"active"`, 1)
	for _, c := range []struct {
		row  string
		want bool
	}{
		{active, false},
		{strings.Replace(active, "}\n", `,"zero_by":"2026-01-01"}`+"\n", 1), true},
	} {
		if err := os.WriteFile(at, []byte(c.row), 0o600); err != nil {
			t.Fatal(err)
		}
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
	for _, name := range names {
		if err := os.Rename(name, filepath.Join(book, filepath.Base(name))); err != nil {
			t.Fatal(err)
		}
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
		rules, err := os.ReadFile(filepath.Join(book, "rules.jsonl"))
		if code != 0 || err != nil || !strings.Contains(string(rules), c.made) {
			t.Errorf("gragas %v in %s: exit %d, %v, want rulebook/rules.jsonl to hold %s\n%s\n%s", c.args, c.from, code, err, c.made, rules, said)
		}
	}
	for _, name := range []string{"rules.jsonl", "history.jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s beside rulebook/: %v, want none", name, err)
		}
	}
}
