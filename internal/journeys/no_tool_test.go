package journeys

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestStatusSaysWhichRulesNoToolCanJudge: a made-up project with a rule a
// tool checks, a rule whose review binding says why no tool can judge it, and
// a rule whose review binding says nothing. status counts the two readers'
// rules apart, the reason is shown wherever the rule is, and a record without
// the two numbers is said to have none. Risk: a rule with no check yet read as
// one no tool can judge.
func TestStatusSaysWhichRulesNoToolCanJudge(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	shortFolders(t, env)
	const reason = "only a person can say whether a name is apt"
	rule := func(id, binding string) string {
		return `{"id":"` + id + `","statement":"Name it aptly.","strength":"must","status":"active","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[` + binding + `]}` + "\n"
	}
	review := func(more string) string {
		return `{"tool":"review","target":"prose","entry":"apt names","severity":"error","rung":6,"run_point":"review"` + more + `}`
	}
	book := plus(projectBook(), map[string]string{
		"tools.jsonl": toolRows("review", "task"),
		rulesFile: gateRule + rule("go.errors.2", review(`,"no_tool":`+strconv.Quote(reason))) +
			rule("go.errors.3", review("")),
	})
	source := releaseRepoOf(t, env, book)
	dir := projectRepo(t, "gate")
	holdTiers(t, dir, "gate")
	releasePin(t, dir, source)
	upgradeLock(t, dir, "example", "1.0.0", book)
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
	run(t, dir, env, "check")

	status := run(t, dir, env, "status")
	ends(t, "status", status, 0, "no tool can judge", "go.errors.2", reason)
	_, rules, _ := strings.Cut(status.stdout, "\nRules\n")
	uitest.Golden(t, "status-no-tool-80", scrub(rules, dir))

	ends(t, "explain", run(t, dir, env, "explain", "go.errors.2"), 0, "no tool can judge it: "+reason)
	ends(t, "the list", run(t, dir, env, "check", "--list"), 0, "no tool can judge it: "+reason)

	type split struct {
		NoTool     int `json:"no_tool"`
		NoCheckYet int `json:"no_check_yet"`
	}
	var holds struct {
		Holds struct {
			Reader   int
			ReaderBy *split `json:"reader_by"`
			Required struct {
				Reader   int
				ReaderBy *split `json:"reader_by"`
			}
		}
	}
	record := read(t, dir, filepath.Join(".gragas", "holds.json"))
	if err := json.Unmarshal([]byte(record), &holds); err != nil {
		t.Fatal(err)
	}
	h, one := holds.Holds, split{NoTool: 1, NoCheckYet: 1}
	if h.Reader != 2 || h.ReaderBy == nil || *h.ReaderBy != one || h.Required.Reader != 2 || h.Required.ReaderBy == nil || *h.Required.ReaderBy != one {
		t.Errorf("the record counts the readers' rules otherwise:\n%s", record)
	}
	for args, says := range map[string][]string{
		"status --json":              {`"no_tool":"` + reason + `"`, `"reader_by":{"no_tool":1,"no_check_yet":1}`},
		"check --list --json":        {`"no_tool":"` + reason + `"`},
		"explain go.errors.2 --json": {`"no_tool":"` + reason + `"`},
	} {
		r := run(t, dir, env, strings.Fields(args)...)
		got := strings.NewReplacer(" ", "", "\n", "").Replace(r.stdout)
		for _, s := range says {
			if !strings.Contains(got, strings.ReplaceAll(s, " ", "")) {
				t.Errorf("%s: lacks %s\n%s%s", args, s, r.stdout, r.stderr)
			}
		}
	}

	var whole map[string]any
	if err := json.Unmarshal([]byte(record), &whole); err != nil {
		t.Fatal(err)
	}
	counts, _ := whole["holds"].(map[string]any)
	delete(counts, "reader_by")
	without, err := json.Marshal(whole)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, filepath.Join(".gragas", "holds.json"), string(without)+"\n")
	ends(t, "status of a record without the two numbers", run(t, dir, env, "status"), 0, "not split: run gragas check")
}

// TestANoToolWhereItCantStandIsRefused: no_tool on a binding that is no
// review, and on a rule a tool's check holds, is refused by name. Risk: a
// checked rule counted as one no tool can judge.
func TestANoToolWhereItCantStandIsRefused(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "200"
	tool := func(more string) string {
		return `{"tool":"task","target":"config","entry":"gate","severity":"error","rung":0,"run_point":"push"` + more + `}`
	}
	review := `{"tool":"review","target":"prose","entry":"apt names","severity":"error","rung":6,"run_point":"review","no_tool":"a person says"}`
	for name, c := range map[string]struct{ bindings, says string }{
		"on a tool's binding":   {tool(`,"no_tool":"a person says"`), "a binding's no_tool stands at rung 6 alone"},
		"beside a tool's check": {tool("") + "," + review, "a rule with no_tool has no tool's check that is not off"},
	} {
		head, _, _ := strings.Cut(gateRule, `[{"tool"`)
		book := plus(projectBook(), map[string]string{
			"tools.jsonl": toolRows("review", "task"),
			rulesFile:     head + "[" + c.bindings + "]}\n",
		})
		dir := projectRepoOf(t, book, bookPin, "gate")
		holdTiers(t, dir, "gate")
		r := run(t, dir, env, "check")
		if got := flat(r.stdout + r.stderr); r.code == 0 || !strings.Contains(got, c.says) {
			t.Errorf("no_tool %s: exit %d, want a refusal saying %q\n%s%s", name, r.code, c.says, r.stdout, r.stderr)
		}
	}
}
