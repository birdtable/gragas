package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ownTables are the tables of a project's own folder, whose part is acme.
func ownTables(rules string) map[string]string {
	swap := strings.NewReplacer(`"go.errors"`, `"acme.errors"`, `"go"`, `"acme"`)
	return map[string]string{
		"own/dimensions.jsonl":                 vDimensions,
		"own/tags.jsonl":                       swap.Replace(vTags),
		"own/tag_relations.jsonl":              swap.Replace(vRelations),
		"own/language/acme/rules/errors.jsonl": rules,
	}
}

// TestCheckListHoldsAProjectsOwnRules: a project's own draft and the rule that
// replaces one of the rulebook are in check --list, and the replaced one is not.
//
// Risk: a project's own rules are in no list.
func TestCheckListHoldsAProjectsOwnRules(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "200"
	const rules = `{"id":"acme.errors.1","statement":"Name the caller."}` + "\n" +
		`{"id":"acme.errors.2","statement":"Wrap an error with its caller.","strength":"may","status":"active","origin":"authored","replaces":{"rule":"go.errors.1","reason":"ours says more"},"tags":["acme","acme.errors"]}` + "\n"
	pin := strings.Replace(bookPin, `"format":1,`, `"format":1,"own":"own","name":"acme",`, 1)
	dir := projectRepoOf(t, projectBook(), pin, "gate")
	holdTiers(t, dir, "gate")
	put(t, dir, ownTables(rules))
	r := run(t, dir, env, "check", "--list")
	for _, want := range []string{"acme.errors.1 (should, proposed, your own draft)", "acme.errors.2 (may, active, your own)", "skipped in . because ours says more"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("exit %d: the list lacks %s\n%s%s", r.code, want, r.stdout, r.stderr)
		}
	}
	if !strings.Contains(r.stdout, "go.errors.1 (must, active): left out") {
		t.Errorf("the replaced rule is not listed as left out\n%s", r.stdout)
	}
	whole := run(t, dir, env, "check")
	if said := strings.Join(strings.Fields(whole.stdout), " "); !strings.Contains(said, "replaces of go.errors.1: left out by your own acme.errors.2") {
		t.Errorf("exit %d: check does not list the replaced rule\n%s%s", whole.code, whole.stdout, whole.stderr)
	}
	why := run(t, dir, env, "explain", "acme.errors.1")
	if why.code != 0 || !strings.Contains(why.stdout, "Name the caller.") {
		t.Errorf("exit %d: explain does not hold the draft\n%s%s", why.code, why.stdout, why.stderr)
	}
	holds, err := os.ReadFile(filepath.Join(dir, ".gragas", "holds.json"))
	if err != nil || strings.Contains(string(holds), "acme.") {
		t.Errorf("the record of the rulebook's holds has an own rule, or is not written: %v\n%s", err, holds)
	}
}

// TestAnOwnRuleThatMayNotStandIsRefused: an own id under another first word, a
// linter setting with no example, a replaced rule the rulebook lacks and a
// name the rulebook has as a part each end not ready, with the reason said.
//
// Risk: a project's folder takes over an id of the rulebook, or holds a rule
// nothing shows to work.
func TestAnOwnRuleThatMayNotStandIsRefused(t *testing.T) {
	t.Parallel()
	const bound = `,"strength":"must","status":"active","origin":"authored","tags":["acme","acme.errors"],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":"task","target":"config","entry":"gate","severity":"error","rung":0,"run_point":"push"}]}`
	for _, c := range []struct{ name, pinned, rule, want string }{
		{"another first word", "acme", `{"id":"beta.errors.1","statement":"Name the caller."}`, `does not start with "acme"`},
		{"no example", "acme", `{"id":"acme.errors.1","statement":"Hold the gate."` + bound, "names no pair"},
		{"replaces nothing there", "acme", `{"id":"acme.errors.1","statement":"Name the caller.","replaces":{"rule":"go.errors.9","reason":"ours"}}`, "does not have"},
		{"a part of the rulebook", "go", `{"id":"go.errors.7","statement":"Name the caller."}`, "a part of the rulebook"},
	} {
		env := ruleEnv(t)
		env["COLUMNS"] = "200"
		pin := strings.Replace(bookPin, `"format":1,`, `"format":1,"own":"own","name":"`+c.pinned+`",`, 1)
		dir := projectRepoOf(t, projectBook(), pin, "gate")
		put(t, dir, ownTables(c.rule+"\n"))
		// the part of the id is a tag, so that the load itself takes the rule
		if first, _, _ := strings.Cut(strings.TrimPrefix(c.rule, `{"id":"`), "."); first != "acme" {
			other := strings.NewReplacer(`"go.errors"`, `"`+first+`.errors"`, `"go"`, `"`+first+`"`)
			put(t, dir, map[string]string{"own/tags.jsonl": other.Replace(vTags), "own/tag_relations.jsonl": other.Replace(vRelations)})
		}
		put(t, dir, map[string]string{"own/sources.jsonl": goSource, "own/tools.jsonl": toolRows("task")})
		r := run(t, dir, env, "check", "--list")
		if said := strings.Join(strings.Fields(r.stdout+r.stderr), " "); r.code != 4 || !strings.Contains(said, c.want) {
			t.Errorf("%s: exit %d, want 4 and %q\n%s", c.name, r.code, c.want, said)
		}
	}
}

// TestAReplacesInTheRulebookSwitchesNothingOff: replaces holds in a project's
// own folder alone.
//
// Risk: another party's rulebook switches off a rule it was not asked about.
func TestAReplacesInTheRulebookSwitchesNothingOff(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "200"
	book := projectBook()
	book[rulesFile] = gateRule + `{"id":"go.errors.2","statement":"Name the caller.","tags":["go","go.errors"],"replaces":{"rule":"go.errors.1","reason":"ours says more"}}` + "\n"
	dir := projectRepoOf(t, book, bookPin, "gate")
	holdTiers(t, dir, "gate")
	r := run(t, dir, env, "check", "--list")
	if !strings.Contains(r.stdout, "go.errors.1") {
		t.Errorf("exit %d: the rulebook's replaces took go.errors.1 off the list\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// TestProveRunsOnAProjectsOwnFolder: prove reads the folder a pin names as own,
// which holds no rulebook.json, as a rulebook.
//
// Risk: a project cannot prove its own rules.
func TestProveRunsOnAProjectsOwnFolder(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	pin := strings.Replace(bookPin, `"format":1,`, `"format":1,"own":"own","name":"acme",`, 1)
	dir := projectRepoOf(t, projectBook(), pin, "gate")
	put(t, dir, ownTables(`{"id":"acme.errors.1","statement":"Name the caller."}`+"\n"))
	r := run(t, filepath.Join(dir, "own"), env, "prove")
	if r.code != 0 {
		t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// TestValidatePassesOnAnOwnFolderWithARulebook: with a rulebook.json beside its
// tables, a project's own folder is a rulebook validate passes.
//
// Risk: a project cannot make its own rules a rulebook of their own.
func TestValidatePassesOnAnOwnFolderWithARulebook(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepoOf(t, projectBook(), bookPin, "gate")
	put(t, dir, ownTables(`{"id":"acme.errors.1","statement":"Name the caller."}`+"\n"))
	put(t, dir, map[string]string{"own/rulebook.json": strings.Replace(projectBook()["rulebook.json"], `"name":"journeys"`, `"name":"acme"`, 1)})
	r := run(t, filepath.Join(dir, "own"), env, "validate")
	if r.code != 0 {
		t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// ownBound is an own rule that binds the gate task at severity, with rest, the
// members that follow, and the files of its folder.
func ownBound(severity, rest string) map[string]string {
	rule := `{"id":"acme.errors.1","statement":"Hold the gate.","strength":"must","status":"active","origin":"authored","tags":["acme","acme.errors"],"pairs":[{"number":1,"target":"config"}],"sources":[{"ref":"effective-go","backs":"statement"}],` +
		`"bindings":[{"tool":"task","target":"config","entry":"gate","severity":"` + severity + `","rung":0,"run_point":"push","pair":1` + rest + `}]}` + "\n"
	return plus(ownTables(rule), map[string]string{
		"own/sources.jsonl": goSource, "own/tools.jsonl": toolRows("task"),
		"own/pairs/acme.errors.1/1/good.txt": "good\n", "own/pairs/acme.errors.1/1/bad.txt": "bad\n",
	})
}

// TestAnOwnSettingAgainstTheRulebooks: an own rule that sets a key of the
// rulebook another way ends check not ready; the same setting, and a stricter
// one that tightens the rulebook's rule, do not.
//
// Risk: a project's rule takes a check of the rulebook away without saying so.
func TestAnOwnSettingAgainstTheRulebooks(t *testing.T) {
	t.Parallel()
	pin := strings.Replace(bookPin, `"format":1,`, `"format":1,"own":"own","name":"acme",`, 1)
	for _, c := range []struct {
		name, theirs, ours, rest string
		code                     int
	}{
		{"another severity", "error", "warning", "", 4},
		{"the same", "error", "error", "", 0},
		{"stricter, tightening", "warning", "error", `,"tightens":"go.errors.1"`, 0},
	} {
		env := ruleEnv(t)
		env["COLUMNS"] = "200"
		book := projectBook()
		book[rulesFile] = strings.Replace(gateRule, `"severity":"error"`, `"severity":"`+c.theirs+`"`, 1)
		dir := projectRepoOf(t, book, pin, "gate")
		holdTiers(t, dir, "gate")
		put(t, dir, ownBound(c.ours, c.rest))
		r := run(t, dir, env, "check", "--list")
		said := strings.Join(strings.Fields(r.stdout+r.stderr), " ")
		if r.code != c.code {
			t.Errorf("%s: exit %d, want %d\n%s", c.name, r.code, c.code, said)
		}
		if c.code == 4 && (!strings.Contains(said, "go.errors.1") || !strings.Contains(said, "acme.errors.1") || !strings.Contains(said, "tightens")) {
			t.Errorf("%s: the refusal does not name both rules and a way out\n%s", c.name, said)
		}
	}
}
