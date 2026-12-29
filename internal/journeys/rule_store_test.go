package journeys

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestTheRuleCommandGoldens: gragas rule with no word shows the words that
// change a rule, at three widths. Each golden is new and is read by a person in
// the diff before it lands (tests.generated.5).
// Risk: the command a person reaches for to change a rule stops naming its
// words, or its help names a rule that can go away.
func TestTheRuleCommandGoldens(t *testing.T) {
	t.Parallel()
	for _, cols := range []string{"80", "60", "40"} {
		dir, env := t.TempDir(), ruleEnv(t)
		env["COLUMNS"] = cols
		r := run(t, dir, env, "rule")
		if r.code != 0 {
			t.Fatalf("%s columns: exit %d\n%s%s", cols, r.code, r.stdout, r.stderr)
		}
		for _, word := range []string{"new", "edit", "retire"} {
			if !strings.Contains(r.stdout, word) {
				t.Errorf("%s columns: the help does not name %q\n%s", cols, word, r.stdout)
			}
		}
		uitest.Golden(t, "rule-help-"+cols, transcript([]string{"rule"}, r))
	}
}

// ruleRun runs gragas rule in a rulebook folder, on the crash child's fixed clock.
func ruleRun(t *testing.T, dir string, args ...string) result {
	t.Helper()
	return fixedClockRun(t, dir, "80", append([]string{"rule"}, args...)...)
}

// fixedClockRun runs the command line in dir in the crash child (gragas-crash
// run, as the command journeys run it), whose clock is fixed, so the time a
// change is recorded at and the digests that follow from it are the same in
// every run. The child says each boundary it passed on stderr as a "point"
// line, which is not the command's output and is left out.
func fixedClockRun(t *testing.T, dir, cols string, args ...string) result {
	t.Helper()
	onRunnerAlone(t, configtest.Inherited(), args)
	env, _ := folders(t)
	settings, _ := settingsFile(t, settingsText(t, map[string]any{"programs": map[string]string{"git": journeyGit(t)}}))
	env["GRAGAS_CONFIG"] = settings
	env["COLUMNS"] = cols
	env["GRAGAS_NAMES_FILE"] = ""
	placedEnv := placed(env)
	kv := make([]string, 0, len(placedEnv))
	for _, k := range slices.Sorted(maps.Keys(placedEnv)) {
		kv = append(kv, k+"="+placedEnv[k])
	}
	res := testenv.Build("cmd/gragas-crash").Dir(dir).Env(kv...).Run(append([]string{"run", "--"}, args...)...)
	if res.Code == -1 {
		t.Fatalf("could not run gragas-crash:\n%s", res.Stderr)
	}
	var kept []string
	for _, line := range strings.SplitAfter(res.Stderr, "\n") {
		if !pointLine.MatchString(strings.TrimSuffix(line, "\n")) {
			kept = append(kept, line)
		}
	}
	return toolchainMasked(t, result{stdout: res.Stdout, stderr: strings.Join(kept, ""), code: res.Code})
}

// TestRuleNewThenValidateIsCleanAndOnlyApplyWrites: in a rulebook init made,
// rule new without --apply shows its plan and writes nothing, and with --apply
// it adds the concern's rule file with its line and one entry to history.jsonl, after which
// validate still ends done with no finding (its count of rules is not the store's yet).
// Risk: the editor writes a line the store refuses, or writes without --apply.
func TestRuleNewThenValidateIsCleanAndOnlyApplyWrites(t *testing.T) {
	t.Parallel()
	dir := newFolder(t)
	if r := initRun(t, dir, "80", append(initFlags(), "--part", "go", "--apply")...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	before := readTree(t, dir)
	args := []string{"new", "--concern", "go.errors", "--statement", "Wrap errors.", "--strength", "must"}
	if r := ruleRun(t, dir, args...); r.code == 0 {
		t.Fatalf("rule new without --apply: exit 0\n%s%s", r.stdout, r.stderr)
	}
	if after := readTree(t, dir); !maps.Equal(before, after) {
		t.Fatalf("rule new without --apply wrote: %v", changedFiles(before, after))
	}
	if r := ruleRun(t, dir, append(args, "--apply")...); r.code != 0 {
		t.Fatalf("rule new --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	changed := changedFiles(before, readTree(t, dir))
	if !slices.Equal(changed, []string{"core/go/rules/errors.jsonl", "history.jsonl"}) {
		t.Fatalf("rule new --apply changed %v, want the concern's rule file and history.jsonl", changed)
	}
	if v := validateRun(t, dir, "80"); v.code != 0 || !strings.Contains(v.stdout, "0 findings") {
		t.Fatalf("validate: exit %d\n%s%s", v.code, v.stdout, v.stderr)
	}
}

// readTree is every file of a folder outside .git, by its slash path.
func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.IsDir() && d.Name() == ".git" {
				return filepath.SkipDir
			}
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		m[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// changedFiles names the files that differ between two trees, sorted.
func changedFiles(a, b map[string]string) []string {
	var out []string
	for p, v := range b {
		if old, ok := a[p]; !ok || old != v {
			out = append(out, p)
		}
	}
	for p := range a {
		if _, ok := b[p]; !ok {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// TestTheRuleEditAndRetireGoldens: rule edit and rule retire in a rulebook
// init made with two draft rules, each plan shown and each applied, with every
// flag the two words take. Each golden is new and is read by a person in the
// diff before it lands (tests.generated.5).
// Risk: the plan of a change to a rule, or its report once written, changes
// shape unseen, or a flag of the two words is never run.
func TestTheRuleEditAndRetireGoldens(t *testing.T) {
	t.Parallel()
	dir := newFolder(t)
	// init too runs on the fixed clock: history.jsonl's first line holds its
	// time, and every later line names the one before it by digest.
	if r := fixedClockRun(t, dir, "80", append([]string{"init"}, append(initFlags(), "--part", "go", "--apply")...)...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	for range 2 {
		args := []string{"new", "--concern", "go.errors", "--statement", "Wrap errors.", "--strength", "must", "--apply"}
		if r := ruleRun(t, dir, args...); r.code != 0 {
			t.Fatalf("rule new --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"rule-edit-statement-80", []string{"edit", "go.errors.1", "--statement", "Wrap every error."}},
		{"rule-edit-strength-80", []string{"edit", "go.errors.1", "--strength", "should"}},
		{"rule-edit-apply-80", []string{"edit", "go.errors.1", "--strength", "should", "--apply"}},
		{"rule-edit-owner-dates-80", []string{"edit", "go.errors.1", "--rule-owner", "", "--review-by", "2027-06-01", "--zero-by", "2027-07-01"}},
		{"rule-retire-80", []string{"retire", "go.errors.2"}},
		{"rule-retire-reason-80", []string{"retire", "go.errors.2", "--reason", "superseded"}},
		{"rule-retire-replaced-by-80", []string{"retire", "go.errors.2", "--replaced-by", "go.errors.1"}},
		{"rule-retire-apply-80", []string{"retire", "go.errors.2", "--replaced-by", "go.errors.1", "--apply"}},
	} {
		r := ruleRun(t, dir, tc.args...)
		uitest.Golden(t, tc.name, scrub(transcript(append([]string{"rule"}, tc.args...), r), dir))
	}
}

// TestTheRulePromoteAndDemoteGoldens: rule promote puts a must rule that holds
// a source and an example pair on trial, on a decision of the rulebook, and
// rule demote takes it back, each plan shown and each applied, with every flag
// the two words take. Each golden is new and is
// read by a reviewer in the diff before it lands.
// Risk: the plan of a step a rule takes, or its report once written, changes
// shape unseen, or a flag of the two words is never run.
func TestTheRulePromoteAndDemoteGoldens(t *testing.T) {
	t.Parallel()
	dir := newFolder(t)
	if r := fixedClockRun(t, dir, "80", append([]string{"init"}, append(initFlags(), "--part", "go", "--apply")...)...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--statement", "Wrap errors.", "--strength", "must", "--apply"); r.code != 0 {
		t.Fatalf("rule new --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	for name, row := range map[string]string{
		"sources.jsonl":   `{"source_id":"go-blog","kind":"standard","title":"The Go blog","locator":"https://go.dev/blog","verified":"2026-11-02"}`,
		"decisions.jsonl": `{"decision_id":"wrap","title":"Wrap","text":"Wrap errors.","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"sam","decided_on":"2026-11-02"}`,
	} {
		filestest.WriteFile(t, filepath.Join(dir, name), []byte(row+"\n"))
	}
	backAndPair(t, dir, "go.errors.1", "go-blog")
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"rule-promote-80", []string{"promote", "go.errors.1", "--decision", "wrap"}},
		{"rule-promote-apply-80", []string{"promote", "go.errors.1", "--decision", "wrap", "--apply"}},
		{"rule-demote-80", []string{"demote", "go.errors.1", "--reason", "superseded"}},
		{"rule-demote-apply-80", []string{"demote", "go.errors.1", "--reason", "superseded", "--apply"}},
	} {
		r := ruleRun(t, dir, tc.args...)
		if r.code != 0 && slices.Contains(tc.args, "--apply") {
			t.Fatalf("%s: exit %d\n%s%s", tc.name, r.code, r.stdout, r.stderr)
		}
		uitest.Golden(t, tc.name, scrub(transcript(append([]string{"rule"}, tc.args...), r), dir))
	}
}

// TestValidateNamesTheFileAndLineOfASecondRowOfOneKey: two rows of the
// rulebook's tables that share a key end validate, which names the table file
// and the line of the second.
// Risk: a rule written twice passes, or the refusal names no place to mend.
func TestValidateNamesTheFileAndLineOfASecondRowOfOneKey(t *testing.T) {
	t.Parallel()
	dir := newFolder(t)
	if r := initRun(t, dir, "80", append(initFlags(), "--part", "go", "--apply")...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--statement", "Wrap errors.", "--strength", "must", "--apply"); r.code != 0 {
		t.Fatalf("rule new --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	rules := filepath.Join(dir, "core", "go", "rules", "errors.jsonl")
	line, err := os.ReadFile(rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rules, append(line, line...), 0o600); err != nil {
		t.Fatal(err)
	}
	v := validateRun(t, dir, "200")
	out := v.stdout + v.stderr
	if v.code == 0 || !strings.Contains(out, "core/go/rules/errors.jsonl") || !strings.Contains(out, "line 2") {
		t.Errorf("validate: exit %d\n%s%s\nwant it red, naming the rule file and line 2", v.code, v.stdout, v.stderr)
	}
}

// backAndPair writes on the line of the rule that the source backs its
// statement and that an example pair shows it.
func backAndPair(t *testing.T, dir, rule, source string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*", "*", "rules", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		lines := strings.Split(read(t, filepath.Dir(file), filepath.Base(file)), "\n")
		for i, line := range lines {
			if !strings.Contains(line, strconv.Quote(rule)) {
				continue
			}
			row := map[string]any{}
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				t.Fatal(err)
			}
			row["sources"] = []map[string]any{{"ref": source, "backs": "statement"}}
			row["pairs"] = []map[string]any{{"number": 1, "target": "source"}}
			out, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			lines[i] = string(out)
			filestest.WriteFile(t, file, []byte(strings.Join(lines, "\n")))
			return
		}
	}
	t.Fatalf("no rule file holds %s", rule)
}
