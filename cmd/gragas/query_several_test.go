package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAQueryReadsTheJoinedTablesOfTwoRulebooks: a project of two rulebooks is
// queried in the real store. A rule the second holds otherwise is written with
// its name, a rule both hold alike stands once under both names, and a tag the
// two describe two ways keeps both.
// Risk: the joined tables do not load, or one rulebook's row is dropped unseen.
func TestAQueryReadsTheJoinedTablesOfTwoRulebooks(t *testing.T) {
	t.Parallel()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	for i, from := range froms {
		release := filepath.Join(from, "1.0.0")
		scopes := readIn(t, release, "rule_scopes.jsonl")
		writeIn(t, release, "rule_scopes.jsonl", strings.Replace(scopes, `{"rule_id":"go.server.1","scope_id":"http-servers"}`+"\n", "", 1))
		if i == 1 {
			edit(t, release, "rulebook.json", `"name": "example"`, `"name": "second"`)
			edit(t, release, "code/go/rules/errors.jsonl", "handled or passed on", "never dropped")
			edit(t, release, "tags.jsonl", `"description":"Go","dimension_id":"part"`, `"description":"Go, said otherwise","dimension_id":"part"`)
			// a decision that replaces another, both the second's alone
			const rest = `"cited_bindings":[],"cited_rules":[],"cited_sources":[],"decided_on":"2026-10-03","rejected":[],"text":"Said.","title":"Said","who":"alex"}` + "\n"
			writeIn(t, release, "decisions.jsonl", `{"decision_id":"was","superseded_by":"now",`+rest+`{"decision_id":"now","supersedes":"was",`+rest)
		}
	}
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
	queriesHold(t, cfg, dir, []queried{
		{"SELECT rule_id, statement FROM rules WHERE rule_id LIKE '%go.errors.1' ORDER BY rule_id", []string{"go.errors.1", "second:go.errors.1", "never dropped"}},
		{"SELECT string_agg(rulebook, '+' ORDER BY rulebook) AS names FROM row_rulebooks WHERE table_name = 'rules' AND row_id = 'go.server.1'", []string{"example+second"}},
		{"SELECT 'count-' || count(*) AS n FROM rules WHERE rule_id LIKE '%go.server.1'", []string{"count-1"}},
		{"SELECT rulebook, content FROM row_rulebooks WHERE table_name = 'tags' AND row_id = 'go' ORDER BY rulebook", []string{`"example"`, `"second"`, "said otherwise"}},
		{"agent-rules", []string{`"second"`, "second:go.errors.1"}},
		// what else the agent files are rendered from
		{"agent-index", nil},
		{"SELECT DISTINCT part FROM rule_file_groups WHERE rule_id = 'second:go.errors.1'", []string{`"go"`}},
		{"SELECT 'rows-' || count(*) AS n FROM rulebook", []string{"rows-1"}},
		{"SELECT concat_ws(' ', decision_id, supersedes, superseded_by) AS d FROM decisions ORDER BY 1", []string{"second:now second:was", "second:was second:now"}},
	})
}

// TestAQueryOnOneRulebookNamesNoRulebookBesideItsRows: a project on one
// rulebook reads the rows it read before, its ids bare, and row_rulebooks is
// empty there.
//
// Risk: one rulebook's ids are prefixed, or a row of it is said to be another's.
func TestAQueryOnOneRulebookNamesNoRulebookBesideItsRows(t *testing.T) {
	t.Parallel()
	from := fixtureRelease(t)
	cfg, dir := projectOfReleases(t, []string{from}, []string{"example"})
	queriesHold(t, cfg, dir, []queried{
		{"SELECT 'rows-' || count(*) AS n FROM row_rulebooks", []string{"rows-0"}},
		{"SELECT 'bare-' || count(*) AS n FROM rules WHERE rule_id = 'go.errors.1'", []string{"bare-1"}},
		{"SELECT 'booked-' || count(*) AS n FROM rules WHERE contains(rule_id, ':')", []string{"booked-0"}},
		{"agent-rules", []string{`"example"`, "go.errors.1"}},
	})
}

// TestSeveralRulebooksThatEachExtendOneAreRefusedForThat: the refusal of a
// query over two rulebooks that each build on a base no release has composed
// says that, and not
// that the rulebook does not load.
// Risk: the joined tables are held to one rulebook's checks at a load.
func TestSeveralRulebooksThatEachExtendOneAreRefusedForThat(t *testing.T) {
	t.Parallel()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	for i, from := range froms {
		release := filepath.Join(from, "1.0.0")
		parent := []string{"parent-one", "parent-two"}[i]
		edit(t, release, "rulebook.json", `"owners": [`, `"base": {"name": "`+parent+`", "version": "1.0.0", "source": "https://example.com/p.git", "fingerprint": "t2:ab78351089603a19341bd2b875a5f7348d516b1d60335727c5e54c1e62131640"},`+"\n"+`  "owners": [`)
		if i == 1 {
			edit(t, release, "rulebook.json", `"name": "example"`, `"name": "second"`)
		}
	}
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
	code, said := ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), "query", "SELECT 1", "--json")
	if code == 0 || !strings.Contains(said, "takes rules from parent-one") {
		t.Errorf("gragas query: exit %d, want the refusal that names parent\n%s", code, said)
	}
}

// TestAQueryIsRefusedForALaterRulebooksBaseThatIsNotInIt: of two rulebooks,
// the second names a base its layers do not hold. query is refused and names
// that base, whether the first has no base or has its own layers, and answers
// once the second's layer is there.
// Risk: the joined tables say the first rulebook's base alone, and a query
// answers from a part of the rules.
func TestAQueryIsRefusedForALaterRulebooksBaseThatIsNotInIt(t *testing.T) {
	t.Parallel()
	layer := func(name string) string {
		return `{"name": "` + name + `", "version": "1.0.0", "source": "https://example.com/p.git", "fingerprint": "t2:ab78351089603a19341bd2b875a5f7348d516b1d60335727c5e54c1e62131640"}`
	}
	on := func(name string, held bool) string {
		keys := `"base": ` + layer(name) + ",\n  "
		if held {
			keys += `"bases": [` + layer(name) + "],\n  "
		}
		return keys
	}
	for name, c := range map[string]struct {
		first, second string
		refused       bool
	}{
		"the first has no base":            {"", on("under-second", false), true},
		"the first has its base and layer": {on("under-first", true), on("under-second", false), true},
		"each base is in":                  {on("under-first", true), on("under-second", true), false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
			for i, from := range froms {
				release := filepath.Join(from, "1.0.0")
				edit(t, release, "rulebook.json", `"owners": [`, []string{c.first, c.second}[i]+`"owners": [`)
				if i == 1 {
					edit(t, release, "rulebook.json", `"name": "example"`, `"name": "second"`)
				}
			}
			cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
			code, said := ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), "query", "SELECT 1", "--json")
			if (code != 0) != c.refused || c.refused && !strings.Contains(said, "takes rules from under-second") {
				t.Errorf("gragas query: exit %d\n%s", code, said)
			}
		})
	}
}

// TestAnAgentFileOfTwoRulebooksHoldsTheRulesOfEach: the rule file written from
// the joined tables of two rulebooks holds each rule under the id the project
// writes, a shared one once.
// Risk: the file holds one rulebook's rules, or a shared rule twice.
func TestAnAgentFileOfTwoRulebooksHoldsTheRulesOfEach(t *testing.T) {
	t.Parallel()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	second := filepath.Join(froms[1], "1.0.0")
	edit(t, second, "rulebook.json", `"name": "example"`, `"name": "second"`)
	edit(t, second, "code/go/rules/errors.jsonl", "handled or passed on", "never dropped")
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
	store, again := porttest.KeepLoad(hoststore.New(storeFiles(), nil, coreapi.StoreFill()...))
	if code, said := ranOver(t.Context(), t, cfg, dir, store, "query", "SELECT 1", "--json"); code != 0 {
		t.Fatalf("gragas query: exit %d\n%s", code, said)
	}
	rb, err := again(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	files, err := coreapi.AgentRules(t.Context(), testWorld(t, nil, config.Config{}).Assets, rb, listHarness(), coreapi.AgentSaid{})
	if err != nil {
		t.Fatalf("AgentRules: %v", err)
	}
	var text strings.Builder
	for _, f := range files {
		text.WriteString("== " + f.Path + "\n" + f.Text)
	}
	if got := text.String(); got != agentFilesOfTwo {
		t.Errorf("the rule files of two rulebooks are\n%q\nwant\n%q", got, agentFilesOfTwo)
	}
}

// agentFilesOfTwo is what they hold.
const agentFilesOfTwo = "== .harness/example-go-lang-go.md\n---\nglobs:\n  - \"**/*.go\"\n---\n# Rules no tool is proven to check\n\n" +
	"For files tagged lang-go. No tool is proven to check these: hold them yourself.\n\ngo.errors.1: A returned error is handled or passed on.\n" +
	"== .harness/second-go-lang-go.md\n---\nglobs:\n  - \"**/*.go\"\n---\n# Rules no tool is proven to check\n\n" +
	"For files tagged lang-go. No tool is proven to check these: hold them yourself.\n\nsecond:go.errors.1: A returned error is never dropped.\n"

// fixtureRelease is a folder source that holds the fixture's release as 1.0.0.
func fixtureRelease(t *testing.T) string {
	t.Helper()
	from := testenv.TempDir(t)
	if err := os.CopyFS(filepath.Join(from, "1.0.0"), os.DirFS("../../internal/core/release/testdata/folder/1.0.0")); err != nil {
		t.Fatal(err)
	}
	return from
}

// projectOfReleases is a committed Go project on the release of each folder of
// froms, under the name of names at its place.
func projectOfReleases(t *testing.T, froms, names []string, more ...string) (config.Config, string) {
	t.Helper()
	cfg := lockConfig(t)
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := testenv.TempDir(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	args := []string{"init", "--kind", "project", "--tags", "part:go", "--apply"}
	args = append(args, more...)
	for i, from := range froms {
		args = append(args, "--rulebook", names[i], "--from", filepath.ToSlash(from), "--version", "1.0.0")
	}
	if _, code, said := loadsOf(t, cfg, dir, args...); code != 0 {
		t.Fatalf("gragas init --apply: exit %d\n%s", code, said)
	}
	// a file for the rules to reach: the facts are of what HEAD holds
	writeIn(t, dir, "go.mod", "module example.com/m\n\ngo 1.25\n")
	writeIn(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	configtest.MustGit(t, dir, nil, "add", "go.mod", "main.go", ".gragas")
	configtest.MustGit(t, dir, nil, "commit", "-q", "-m", "a file")
	return cfg, dir
}

// queried is a query and what its answer holds.
type queried struct {
	ask  string
	want []string
}

// queriesHold runs each query in dir and looks for what its answer holds.
func queriesHold(t *testing.T, cfg config.Config, dir string, asked []queried) {
	t.Helper()
	for _, c := range asked {
		code, said := ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), "query", c.ask, "--json")
		if code != 0 {
			t.Fatalf("gragas query %s: exit %d\n%s", c.ask, code, said)
		}
		for _, want := range c.want {
			if !strings.Contains(said, want) {
				t.Errorf("gragas query %s: no %q in\n%s", c.ask, want, said)
			}
		}
	}
}

// TestAQueryReadsTheValueThatHoldsOfTwoRulebooks: two rulebooks bind one
// setting two ways, and query reads at both rules the value that holds: that
// of the rulebook init was told to choose, and then the one its line of change
// is edited to.
// Risk: an agent is told the losing rulebook's value.
func TestAQueryReadsTheValueThatHoldsOfTwoRulebooks(t *testing.T) {
	t.Parallel()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	for i, from := range froms {
		release := filepath.Join(from, "1.0.0")
		if i == 1 {
			edit(t, release, "rulebook.json", `"name": "example"`, `"name": "second"`)
		}
		value := []string{"10", "5"}[i]
		writeIn(t, release, "tools.jsonl", `{"description":"standin","hand_written_presets":false,"tool_id":"standin"}`+"\n")
		edit(t, release, "code/go/rules/errors.jsonl", `"id":"go.errors.1",`,
			`"id":"go.errors.1","bindings":[{"tool":"standin","target":"config","entry":"depth","value":`+value+`,"severity":"error","rung":0,"run_point":"edit"}],`)
	}
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"}, "--choose", "second:go.errors.1:ours")
	const ask = "SELECT string_agg(rule_id || '=' || CAST(entry_value AS VARCHAR), ' ' ORDER BY rule_id) AS held FROM bindings WHERE entry_value IS NOT NULL"
	queriesHold(t, cfg, dir, []queried{{ask, []string{"go.errors.1=5 second:go.errors.1=5"}}})
	edit(t, dir, ".gragas/pin.json", `"value": 5,`, `"value": 8,`)
	commitHead(t, dir)
	queriesHold(t, cfg, dir, []queried{{ask, []string{"go.errors.1=8 second:go.errors.1=8"}}})
}

// TestAnAgentFileOfTwoRulebooksStandsAPrivateRuleByNumber: in a project whose
// pin is not marked private, the agent opt-in over the real store writes the
// rule of a private rulebook by its number, and a rule both hold alike once
// with the public words, in either order of the pin.
// Risk: the private words are written to a file, or the public ones are cut.
func TestAnAgentFileOfTwoRulebooksStandsAPrivateRuleByNumber(t *testing.T) {
	t.Parallel()
	const shared = `{"id":"go.errors.2","statement":"An error names what failed.","strength":"should","status":"active","origin":"authored","scopes":["go-files"],"tags":["go","go.errors"],"reasoning":{"definition":"The error says which step failed.","pros":["a failure is found"],"cons":[]}}` + "\n"
	for _, c := range []struct {
		names []string
		want  string
	}{{[]string{"example", "second"}, agentFilesWithOneCut}, {[]string{"second", "example"}, agentFilesCutFirst}} {
		names := c.names
		froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
		for i, from := range froms {
			release := filepath.Join(from, "1.0.0")
			rules := readIn(t, release, "code/go/rules/errors.jsonl")
			writeIn(t, release, "code/go/rules/errors.jsonl", rules+shared)
			if names[i] == "second" {
				edit(t, release, "rulebook.json", `"name": "example"`, `"name": "second", "private": true`)
				edit(t, release, "code/go/rules/errors.jsonl", "handled or passed on", "never dropped")
			}
		}
		cfg, dir := projectOfReleases(t, froms[:], names)
		if got := agentFilesWritten(t, cfg, dir); got != c.want {
			t.Errorf("pin %v: the files for agents are\n%q\nwant\n%q", names, got, c.want)
		}
	}
}

// agentFilesWithOneCut is what they hold where the public rulebook stands
// first in the pin, and agentFilesCutFirst where the private one does: the
// first one's rule keeps its bare id.
const (
	agentFilesWithOneCut = agentIndexHead +
		"- go.errors: 3 not checked by a tool\n" + oneCutLines +
		"- go: 3 not checked by a tool\n" + oneCutLines +
		"== .harness/example-go-lang-go.md\n" + agentRuleHead + "go.errors.1: A returned error is handled or passed on.\ngo.errors.2: An error names what failed.\n" +
		"== .harness/second-go-lang-go.md\n" + agentRuleHead + "second:go.errors.1: " + model.HeldText + "\n"

	agentFilesCutFirst = agentIndexHead +
		"- go.errors: 3 not checked by a tool\n" + cutFirstLines +
		"- go: 3 not checked by a tool\n" + cutFirstLines +
		"== .harness/example-go-lang-go.md\n" + agentRuleHead + "example:go.errors.1: A returned error is handled or passed on.\n" +
		"== .harness/second-go-lang-go.md\n" + agentRuleHead + "go.errors.1: " + model.HeldText + "\ngo.errors.2: An error names what failed.\n"

	agentIndexHead = "== .harness/rules.md\n# The rules of this project\n\ngragas holds them. `gragas explain <path>` gives the rules a file is held to, and `gragas explain <id>` explains one rule.\n" +
		"Each subject says how many of its rules no tool checks: those are yours to hold.\n\n## Source files\n\n"
	agentRuleHead = "---\nglobs:\n  - \"**/*.go\"\n---\n# Rules no tool is proven to check\n\nFor files tagged lang-go. No tool is proven to check these: hold them yourself.\n\n"
	oneCutLines   = "  - go.errors.1: A returned error is handled or passed on.\n  - go.errors.2: An error names what failed.\n  - second:go.errors.1: " + model.HeldText + "\n"
	cutFirstLines = "  - example:go.errors.1: A returned error is handled or passed on.\n  - go.errors.1: " + model.HeldText + "\n  - go.errors.2: An error names what failed.\n"
)

// trusting is a Trust under which every plugin is approved, so no approval is
// recorded on the machine.
type trusting struct{ port.Trust }

func (trusting) Approved(context.Context, model.Digest) (bool, error) { return true, nil }

// agentFilesWritten opts the project in dir in to a stand-in harness, over
// main's ports and the real store, and returns every file it wrote.
func agentFilesWritten(t *testing.T, cfg config.Config, dir string) string {
	t.Helper()
	wasm := []byte("\x00asm\x01\x00\x00\x00standin")
	w := testWorld(t, nil, cfg)
	// the name the tree answers is the folder's: dir may reach it through a
	// link or a short name
	root, err := w.Tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	bundles := &porttest.Bundles{}
	bundles.Put(string(root), model.PluginRef{Name: "fixture", Version: "1.0.0"}, []byte(`{"contract": 4, "needs": [], "kind": "harness", "name": "fixture", "version": "1.0.0", `+
		`"harness": {"folder": ".harness", "index": "rules.md", "file_pattern": {"field": "globs", "form": "list"}, "hook": {"file": ".harness/settings.json", "event": "BeforeEdit", "matcher": "Edit|Write", "argv": ["gragas", "query", "{query}", "--file-at", "tool_input.file_path", "--hook"]}}, "wasm": "`+porttest.Wasm(wasm)+`"}`+"\n"), wasm)
	w.Bundles, w.Trust = bundles, trusting{w.Trust}
	history, err := historyFor(cfg, coreapi.SayBeforeCut(w.Owned, cfg.NamesFile))("opt-in")
	if err != nil {
		t.Fatal(err)
	}
	remote, err := remoteFor(cfg, w.Tree.(*hostfs.Tree), coreapi.SayBeforeCut(w.Owned, cfg.NamesFile))("opt-in")
	if err != nil {
		t.Fatal(err)
	}
	medium, err := mediumFor(cfg, w.Tree.(*hostfs.Tree), coreapi.SayBeforeCut(w.Owned, cfg.NamesFile))("opt-in")
	if err != nil {
		t.Fatal(err)
	}
	w.History, w.Remote, w.Medium = history, remote, medium
	ask := coreapi.ProjectAsk{Files: coreapi.ProjectNames{Lock: ".gragas/lock.json", Manifest: config.ProjectPath(config.ProjectManifest, "")}, NamesFile: cfg.NamesFile,
		Today:       func() string { return "2026-11-22" },
		Releases:    coreapi.Releases{Cache: config.ReleasesDir(cfg.CacheDir), Contracts: jsonschema.Embedded(w.Assets, contractSchemas)},
		Line:        func(argv []string) (string, error) { return strings.Join(argv, " "), nil },
		OpenHistory: func() (port.History, error) { return history, nil }}
	lines := coreapi.Lines{Command: "gragas init --agents fixture", Applies: "gragas init --agents fixture --apply", Who: "gragas init", NamesFile: cfg.NamesFile}
	out := coreapi.AgentsIn(t.Context(), w, root, []string{"fixture"}, ask)(lines, "opt-in", "v1.2.3").Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("the opt-in: %s, refusal %+v, cause %v", out.Word, out.Refusal, out.Cause)
	}
	var text strings.Builder
	for _, at := range out.Changes {
		if strings.HasSuffix(at, ".md") {
			text.WriteString("== " + at + "\n" + readIn(t, dir, at))
		}
	}
	return text.String()
}
