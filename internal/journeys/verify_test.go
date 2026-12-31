package journeys

import (
	"encoding/json"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/confine"
	testenv "github.com/birdtable/go-testkit"
)

// TestVerifyOfAProjectWhoseToolIsMissingIsNotReadyAndWritesNothing: a project
// set up on a release whose linter is installed nowhere. verify ends not ready
// (4), names the version that is wanted, says the same under --json, and leaves
// every file of the project as it was. In the rulebook's own folder it is
// refused (5) and names prove. Risk: a missing tool taken for a rule that
// holds, or a verify that writes in the project.
func TestVerifyOfAProjectWhoseToolIsMissingIsNotReadyAndWritesNothing(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	source := newKilnSource(t, env)
	release := source.release(t, "")
	dir := newFolder(t)
	put(t, dir, map[string]string{kilnCell("1.4.0"): "a package kiln installed\n"})
	ends(t, "init --apply", run(t, dir, env, append(source.initGoArgs(release), "--apply")...), 0, "done")
	before := filesBelow(t, dir)

	r := run(t, dir, env, "verify")
	ends(t, "verify", r, 4, "not ready", ">=1.0.0 <2.0.0")

	var doc struct {
		Command, Word string
		Rules         []struct{ Rule, Answer string }
	}
	j := run(t, dir, env, "verify", "--json")
	if err := json.Unmarshal([]byte(j.stdout), &doc); err != nil || j.code != 4 || doc.Command != "verify" || doc.Word != "not ready" || len(doc.Rules) == 0 {
		t.Errorf("verify --json: %v, exit %d, %+v\n%s%s", err, j.code, doc, j.stdout, j.stderr)
	}
	for _, rule := range doc.Rules {
		if rule.Answer == "holds" {
			t.Errorf("%s holds with no tool run", rule.Rule)
		}
	}
	if !maps.Equal(filesBelow(t, dir), before) {
		t.Error("verify changed the project's files")
	}

	ends(t, "verify in the rulebook", run(t, source.book, env, "verify"), 5, "gragas prove")
}

// onePair leaves the book one bound rule: base.errors.1, held by the standin's
// no-bad on a pair, the bad side a line that says BAD. Every other binding is
// taken out with its pairs and proof cells, so no other tool is asked for. The
// standin is added and approved in the book, so the release holds its preset,
// reads standin.json as its config, and runs no code of it.
func onePair(t *testing.T, s builtSource) {
	t.Helper()
	const errs, tools, grid = "core/base/rules/errors.jsonl", "tools.jsonl", "proof/grid.json"
	for name, body := range folderFiles(t, s.book) {
		if path.Base(path.Dir(name)) != "rules" || path.Ext(name) != ".jsonl" {
			continue
		}
		lines := strings.SplitAfter(body, "\n")
		for i, line := range lines {
			if head, _, found := strings.Cut(line, `,"bindings":[`); found {
				head, _, _ = strings.Cut(head, `,"pairs":[`)
				lines[i] = head + "}\n"
			}
		}
		write(t, s.book, name, strings.Join(lines, ""))
	}
	lines := strings.SplitAfter(read(t, s.book, errs), "\n")
	bound := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, `{"id":"base.errors.1",`) })
	if bound < 0 {
		t.Fatalf("%s no longer holds base.errors.1", errs)
	}
	lines[bound] = strings.TrimSuffix(lines[bound], "}\n") +
		`,"pairs":[{"number":1,"target":"source"}],"bindings":[{"tool":"standin","target":"source","entry":"no-bad","value":true,"severity":"error","rung":0,"run_point":"push","pair":1,"pair_path":"src/x.txt"}]}` + "\n"
	write(t, s.book, errs, strings.Join(lines, ""))
	var proof map[string]any
	if err := json.Unmarshal([]byte(read(t, s.book, grid)), &proof); err != nil {
		t.Fatalf("read the proof grid: %v", err)
	}
	proof["cells"] = []any{}
	body, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, s.book, grid, string(body)+"\n")
	rows := strings.ReplaceAll(read(t, s.book, tools), `"hand_written_presets":true`, `"hand_written_presets":false`)
	const last = `{"description":"workflow-lint"`
	write(t, s.book, tools, replaced(t, rows, last,
		`{"description":"standin","hand_written_presets":false,"tool_id":"standin"}`+"\n"+last, 1))
	put(t, s.book, map[string]string{"pairs/base.errors.1/1/good.txt": "fine\n", "pairs/base.errors.1/1/bad.txt": "BAD\n"})
	standinApproved(t, s.book, s.env, `"provides": ["entries", "findings", "build"], "delivery": "none", "extends": false, "warning": false, "code_configs": [], "config_loads_code": false, "config": {"files": ["standin.json"]}, "build": {"requires": [], "names": ["standin.conf"], "inputs": [], "mark": true, "own": "project.conf"}`)
	commitAll(t, s.book, s.env)
}

// TestVerifyRunsAPairOverTheProjectsConfig: in a project on a release, the
// built binary runs the rule's example pair through the project's config. It
// holds and ends done (0); with the rule switched off in that config it doesn't
// hold, the file and the setting named, and ends findings (1). The job reaches
// no code of the project, so it is isolated and needs no block. --json says the
// same as one document, and no run changes the project. Risk: a rule switched
// off that verify still says holds, or a run that writes into the project.
func TestVerifyRunsAPairOverTheProjectsConfig(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	onePair(t, source)
	built := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init", run(t, dir, env, "init", "--kind", "project", "--rulebook", built.name,
		"--from", filepath.ToSlash(source.bare), "--version", built.version, "--tags", "part:base", "--publisher", "alex", "--apply"), 0, "done")
	tools, err := confine.Resolve(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	program := testenv.Build("./internal/host/tool/testdata/standin/prog").Install(t, tools, "standin")
	addSettings(t, env["GRAGAS_CONFIG"], map[string]any{"tool-paths": map[string]any{rootName(t, dir): map[string]string{"standin@1.4.2": program}}})

	for _, c := range []struct {
		name, config string
		code         int
		word         string
		answer       string
		says         []string
	}{
		{"holds", "own\n", 0, "done", "holds", []string{"base.errors.1", "holds"}},
		{"switched off", "no-bad off\n", 1, "findings", "doesn't hold", []string{"base.errors.1", "standin.json: no-bad"}},
	} {
		put(t, dir, map[string]string{"standin.json": c.config})
		before := filesBelow(t, dir)
		ends(t, c.name, run(t, dir, env, "verify"), c.code, c.says...)
		r := run(t, dir, env, "verify", "--json")
		ends(t, c.name+" --json", r, c.code)
		var doc struct {
			Word  string
			Rules []struct {
				Rule, Answer string
				Breaks       []struct {
					Tool, Setting string
					Files         []string
				}
			}
		}
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
			t.Fatalf("%s: --json is not one document: %v\n%s", c.name, err, r.stdout)
		}
		if doc.Word != c.word || len(doc.Rules) != 1 || doc.Rules[0].Rule != "base.errors.1" || doc.Rules[0].Answer != c.answer {
			t.Fatalf("%s: word %q, rules %+v; want %q and base.errors.1 %q", c.name, doc.Word, doc.Rules, c.word, c.answer)
		}
		breaks := doc.Rules[0].Breaks
		if c.code == 0 && len(breaks) != 0 || c.code == 1 && (len(breaks) != 1 || breaks[0].Tool != "standin" || breaks[0].Setting != "no-bad" || !slices.Equal(breaks[0].Files, []string{"standin.json"})) {
			t.Errorf("%s: breaks %+v", c.name, breaks)
		}
		if after := filesBelow(t, dir); !maps.Equal(before, after) {
			t.Errorf("%s: verify changed the project:\nbefore %v\nafter %v", c.name, before, after)
		}
	}
}

// TestVerifyOfAToolNoPluginServesIsNotReadyAndWritesNothing: a project whose
// one rule is bound to a tool that no plugin of the project serves. verify ends
// not ready (4), counts the rule as not checked, says why, and leaves every
// file of the project as it was. The screen at 80 columns is a golden: its
// reason names no folder, so it reads the same on every run. Risk: a rule
// nothing ran taken for one that holds, or a verify that writes in the project.
func TestVerifyOfAToolNoPluginServesIsNotReadyAndWritesNothing(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	dir := projectRepo(t, "gate")
	before := filesBelow(t, dir)
	r := run(t, dir, env, "verify")
	ends(t, "verify", r, 4, "not ready",
		"of 1 rule: 0 hold, 0 do not, 1 not checked", "no plugin of the project serves it")
	uitest.Golden(t, "verify-not-ready-80", scrub(transcript([]string{"verify"}, r), dir))
	if !maps.Equal(filesBelow(t, dir), before) {
		t.Error("verify changed the project's files")
	}
}
