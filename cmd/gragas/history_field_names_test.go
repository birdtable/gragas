package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheHistorySchemaTakesTheLineOfEveryGovernanceSetting: each field of the
// governance is changed by the command, and the line it writes holds the
// format's schema.
// Risk: the command writes a history line that validate then refuses.
func TestTheHistorySchemaTakesTheLineOfEveryGovernanceSetting(t *testing.T) {
	t.Parallel()
	values := map[string]string{
		"contribution": "proposals", "checker_publishers": "ada", "checker_second_reviewer": "true",
		"checker_proof": "sandboxed", "decision_required": "true", "trial_releases": "3", "review_days": "90",
	}
	dir := testenv.TempDir(t)
	identity := strings.Replace(realIdentity, `"reasoning_words":0}`, `"reasoning_words":0,"owners":[{"owner_id":"ada","checker_publishers":false}]}`, 1)
	for name, text := range map[string]string{"rulebook.json": identity, realFile: realRules, "history.jsonl": ""} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, full, []byte(text))
	}
	p := testWorld(t, nil, config.Config{StateDir: filepath.Join(testenv.TempDir(t), "state")})
	root := opened(t, p, dir)
	say := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	applied := func(plan *model.RuleStorePlan, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if err := coreapi.ApplyRuleStore(context.Background(), p, root, plan); err != nil {
			t.Fatal(err)
		}
	}
	decision := model.NewDecisionRecord{Slug: "longer", Title: "Longer", Text: "A release is a week.", Rejected: []string{"keep it"}}
	applied(coreapi.PlanDecisionNew(t.Context(), p, model.ChangeAsk{Root: root}, "me", say, decision))
	// The settings are the ones the command itself names when it refuses one it
	// does not know, so a setting added later is taken too.
	_, err := coreapi.PlanDecisionGovern(t.Context(), p, model.ChangeAsk{Root: root}, "me", say,
		model.GovernRulebook{Decision: "longer", Field: "none"})
	var refused *model.RuleRefused
	if !errors.As(err, &refused) {
		t.Fatalf("an unknown setting: %v", err)
	}
	names, ok := strings.CutPrefix(refused.Hint, "give --setting ")
	if !ok || len(strings.Split(names, ", ")) != len(values) {
		t.Fatalf("the settings the command names are %q; give each a value here", refused.Hint)
	}
	for name := range strings.SplitSeq(names, ", ") {
		value, ok := values[name]
		if !ok {
			t.Fatalf("no value to give %s: add one", name)
		}
		req := model.GovernRulebook{Decision: "longer", Field: name, Value: value}
		applied(coreapi.PlanDecisionGovern(t.Context(), p, model.ChangeAsk{Root: root}, "me", say, req))
		history, err := os.ReadFile(filepath.Join(dir, "history.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(history)), "\n")
		line := lines[len(lines)-1]
		if !strings.Contains(line, `"field":"`+name+`"`) {
			t.Fatalf("%s: the last line is of another change: %s", name, line)
		}
		problems, err := p.Schema.Check("v3/history.schema.json", []byte(line), func(s string) string { return s })
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != 0 {
			t.Errorf("%s: the schema refuses the line: %+v", name, problems)
		}
	}
}

// TestTheHistorySchemaTakesTheLineOfAMovedBase: the yes to a base's move writes
// a line that holds the format's schema, and the moved rulebook validates.
// Risk: the yes is refused over its own history line and writes nothing.
func TestTheHistorySchemaTakesTheLineOfAMovedBase(t *testing.T) {
	t.Parallel()
	_, baseDir, baseRun, _ := tablesProject(t)
	edit(t, baseDir, "rulebook.json", `"my-rules"`, `"company"`)
	versions := testenv.TempDir(t)
	released := func(previous ...string) []string {
		t.Helper()
		args := append([]string{"release", "--releases", versions, "--apply"}, previous...)
		if code, said := baseRun(args...); code != 0 {
			t.Fatalf("the base's release: exit %d\n%s", code, said)
		}
		folders, err := os.ReadDir(versions)
		if err != nil {
			t.Fatal(err)
		}
		names := make([]string, len(folders))
		for i, f := range folders {
			names[i] = f.Name()
		}
		return names
	}
	first := released()
	edit(t, baseDir, "rules.jsonl", "Say why.", "Say why, briefly.")
	both := released("--previous", filepath.Join(versions, first[0]))
	second := slices.DeleteFunc(both, func(v string) bool { return slices.Contains(first, v) })
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("the base's releases: %v, then %v", first, second)
	}

	_, dir, run, _ := tablesProject(t)
	edit(t, dir, "rules.jsonl", "base.general.1", "base.general.2")
	edit(t, dir, "rules.jsonl", "Say why.", "Say who.")
	printed := regexp.MustCompile(`t2:[0-9a-f]{64}`)
	onBase := func(fingerprint string) {
		t.Helper()
		was := regexp.MustCompile(`\n\s*"base": \{[^}]*\},`).ReplaceAllString(readIn(t, dir, "rulebook.json"), "")
		base := `"base": {"name": "company", "version": "` + first[0] + `", "source": "` + filepath.ToSlash(versions) + `", "fingerprint": "` + fingerprint + `"},`
		writeIn(t, dir, "rulebook.json", strings.Replace(was, "{", "{\n  "+base, 1))
	}
	onBase(printedOf(t, run, onBase))
	_, said := run("upgrade", "--to", second[0])
	next := printed.FindString(said)
	if next == "" {
		t.Fatalf("the refusal names no fingerprint:\n%s", said)
	}

	if code, said := run("upgrade", "--to", second[0], "--content-hash", next, "--apply"); code != 0 {
		t.Fatalf("gragas upgrade --apply: exit %d\n%s", code, said)
	}

	lines := strings.Split(strings.TrimSpace(readIn(t, dir, "history.jsonl")), "\n")
	line := lines[len(lines)-1]
	if !strings.Contains(line, `"kind":"`+coreapi.BaseUpgradeKind+`"`) {
		t.Fatalf("the last line is of another change: %s", line)
	}
	p := testWorld(t, nil, config.Config{})
	problems, err := p.Schema.Check("v3/history.schema.json", []byte(line), func(s string) string { return s })
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Errorf("the schema refuses the line: %+v", problems)
	}
	if code, said := run("validate"); code != 0 || !strings.Contains(said, " 0 findings") {
		t.Errorf("validate after the move: exit %d\n%s", code, said)
	}
}
