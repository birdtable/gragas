package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/assets"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestAQuerysRuleTrialsAreTheReleasesThatShippedARuleOnTrial: rule_trials has
// a row for each release tag whose history holds an entry that left a rule on
// trial, numbered in version order, for the rules on trial now alone. A
// project pinned to a folder holds none.
// Risk: the releases are ordered as text, so 1.10.0 comes before 1.2.0, a rule
// whose trial is over is listed, or a tag that is no release is counted.
func TestAQuerysRuleTrialsAreTheReleasesThatShippedARuleOnTrial(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	digest := "sha256:" + strings.Repeat("a", 64)
	entry := func(number int, rule string) string {
		return fmt.Sprintf(`{"format":%d,"number":%d,"kind":"demote","entity":"rule:%s","before":{"status":"active"},"after":{"status":"trial"},`+
			`"previous":"%s","who":"a b","when":"2026-01-02T00:00:00Z","plan":"%s"}`, model.FormatVersion, number, rule, digest, digest) + "\n"
	}
	history := readIn(t, dir, "book/history.jsonl")
	rules := strings.NewReplacer(`"go.a.1","statement":"Say why.","strength":"must","status":"active"`, `"go.a.1","statement":"Say why.","strength":"must","status":"trial"`,
		`"go.a.2","statement":"Say how.","strength":"should","status":"active"`, `"go.a.2","statement":"Say how.","strength":"should","status":"trial"`).
		Replace(readIn(t, dir, "book/rules.jsonl"))
	// The rulebook is the top of its own repository, as a released one is.
	book := filepath.Join(dir, "book")
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}} {
		configtest.MustGit(t, book, nil, args...)
	}
	release := func(tag string) {
		t.Helper()
		writeFiles(t, dir, map[string]string{"book/history.jsonl": history})
		for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "--allow-empty", "-m", tag}, {"tag", tag}} {
			configtest.MustGit(t, book, nil, args...)
		}
	}
	writeFiles(t, dir, map[string]string{"book/rules.jsonl": rules})
	history += entry(2, "go.a.1") + entry(3, "go.a.3")
	release("v1.2.0")
	history += entry(4, "go.a.2")
	release("v1.10.0")
	release("v2")
	const all = "SELECT rule_id, version, number FROM rule_trials ORDER BY rule_id, number"
	for folder, want := range map[string][]string{
		"book": {"go.a.1 1.2.0 1", "go.a.1 1.10.0 2", "go.a.2 1.10.0 1"},
		".":    nil,
	} {
		code, said := run(folder, "query", all, "--json")
		var doc struct{ Rows [][]any }
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
			t.Fatalf("in %s: exit %d, %v\n%s", folder, code, err, said)
		}
		var got []string
		for _, r := range doc.Rows {
			got = append(got, strings.TrimSpace(fmt.Sprintln(r...)))
		}
		if !slices.Equal(got, want) {
			t.Errorf("in %s: %q, want %q", folder, got, want)
		}
	}
}

// TestAQuerySaysWhereTheReleasesOfARuleOnTrialWereNotCounted: where a
// statement reads rule_trials, a rule is on trial and the releases cannot be
// counted, the answer says so with why and the way on: a folder outside git, a
// repository with no release tag, a clone made without tags, one cut short and
// a project pinned to a folder. A statement that reads no rule_trials says
// nothing, nor does a rulebook with no rule on trial.
// Risk: an answer with no row is read as a count of none.
func TestAQuerySaysWhereTheReleasesOfARuleOnTrialWereNotCounted(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	const all = "SELECT rule_id, version FROM rule_trials"
	const counted = "the releases that shipped a rule on trial: not counted, since "
	asked := func(folder, sql string) (rows int, notes []string) {
		t.Helper()
		code, said := run(folder, "query", sql, "--json")
		var doc struct {
			Rows       [][]any
			NotChecked []string `json:"not_checked"`
		}
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
			t.Fatalf("in %s: exit %d, %v\n%s", folder, code, err, said)
		}
		return len(doc.Rows), doc.NotChecked
	}
	says := func(folder, why string) {
		t.Helper()
		rows, notes := asked(folder, all)
		if rows != 0 || len(notes) != 1 || !strings.HasPrefix(notes[0], counted) || !strings.Contains(notes[0], why) {
			t.Errorf("in %s: %d rows and %q, want no row and that they were not counted, since %q", folder, rows, notes, why)
		}
		if _, said := run(folder, "query", all); !strings.Contains(said, counted) {
			t.Errorf("in %s: the text does not say it:\n%s", folder, said)
		}
	}
	silent := func(folder, sql string) {
		t.Helper()
		if _, notes := asked(folder, sql); len(notes) != 0 {
			t.Errorf("in %s, %s: says %q, want nothing", folder, sql, notes)
		}
	}
	silent("book", all) // no rule is on trial
	writeFiles(t, dir, map[string]string{"book/rules.jsonl": strings.Replace(readIn(t, dir, "book/rules.jsonl"),
		`"strength":"should","status":"active"`, `"strength":"should","status":"trial"`, 1)})
	says("book", "this folder is not the top of a git repository")
	silent("book", "SELECT rule_id FROM rules")
	says(".", "the project pins a folder")

	book := filepath.Join(dir, "book")
	for _, args := range [][]string{
		{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"},
		{"add", "-A"}, {"commit", "-qm", "one"}, {"commit", "-q", "--allow-empty", "-m", "two"},
	} {
		configtest.MustGit(t, book, nil, args...)
	}
	says("book", "there is no release tag here to count them by; git fetch --tags")
	configtest.MustGit(t, book, nil, "tag", "v1.0.0")
	silent("book", all) // counted: no release shipped it on trial
	// Each clone writes both keys into its own configuration, so the product's
	// git in it runs no auto gc or maintenance.
	from := "file://" + filepath.ToSlash(book)
	for _, args := range [][]string{{"--no-tags", from, "bare"}, {"--depth", "1", from, "cut"}} {
		configtest.MustGit(t, dir, nil, append([]string{"clone", "-q", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)...)
	}
	says("bare", "there is no release tag here")
	says("cut", "shallow clone")
	says("cut", "git fetch --unshallow --tags")
}

// TestThePageRowsHoldEachReleaseOfARuleOnTrial: risk: the page draws a trial's
// releases out of their order, or none.
func TestThePageRowsHoldEachReleaseOfARuleOnTrial(t *testing.T) {
	t.Parallel()
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	trials := map[model.RuleID][]string{"go.errors.2": {"v1.0.0"}, "go.errors.1": {"1.2.0", "1.10.0"}}
	rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil), nil, model.PageStanding{Trials: model.Trials{Releases: trials}})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	const want = `"rule-trials":[{"id":"go.errors.1","version":"1.2.0"},{"id":"go.errors.1","version":"1.10.0"},{"id":"go.errors.2","version":"1.0.0"}]`
	if !strings.Contains(string(doc), want) {
		t.Errorf("the rows hold no %s\n%s", want, doc)
	}
	if !strings.Contains(string(doc), `"not-checked":[]`) {
		t.Errorf("all was counted, and the rows do not say so:\n%s", doc)
	}
}

// TestThePageRowsSayWhereTheReleasesWereNotCounted: risk: the page draws a
// trial that was not counted as one no release has shipped.
func TestThePageRowsSayWhereTheReleasesWereNotCounted(t *testing.T) {
	t.Parallel()
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil), nil, model.PageStanding{Trials: model.Trials{NotCounted: "not counted, since a reason"}})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	const want = `"not-checked":[{"what":"rule-trials","why":"not counted, since a reason"}]`
	if !strings.Contains(string(doc), want) {
		t.Errorf("the rows hold no %s\n%s", want, doc)
	}
}

// TestAPinnedReleasesRuleTrialsAreWhatItsBundleLists: in a project pinned to a
// release, rule_trials holds what the release lists of each rule on trial, in
// its trials.json or else its bundle.
// Risk: a project's page shows no release for a trial, or counts the tags of
// the project's own repository.
func TestAPinnedReleasesRuleTrialsAreWhatItsBundleLists(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{
		"book/rules.jsonl": strings.Replace(readIn(t, dir, "book/rules.jsonl"),
			`"strength":"should","status":"active"`, `"strength":"should","status":"proposed"`, 1),
		"book/example_pairs.jsonl": `{"rule_id":"go.a.2","number":1,"target":"source"}` + "\n",
		"book/decisions.jsonl":     `{"decision_id":"why","title":"Why","text":"Reasons are kept.","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"a","decided_on":"2026-11-01"}` + "\n",
	})
	project, in, _ := pinnedToARelease(t, dir, run, func(source string, in func(string, ...string) string) {
		in(source, "rule", "promote", "go.a.2", "--decision", "why", "--apply")
		for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "a trial"}} {
			configtest.MustGit(t, source, nil, args...)
		}
	})
	var doc struct {
		Rows       [][]any
		NotChecked []string `json:"not_checked"`
	}
	said := in(project, "query", "SELECT rule_id, version, number FROM rule_trials", "--json")
	if err := json.Unmarshal([]byte(said), &doc); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(doc.Rows); got != "[[go.a.2 1.0.0 1]]" {
		t.Errorf("rule_trials = %s, want go.a.2 shipped on trial by 1.0.0", got)
	}
	if len(doc.NotChecked) != 0 {
		t.Errorf("a release with a bundle says %q, want nothing", doc.NotChecked)
	}
}
