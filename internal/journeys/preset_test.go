package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// presetStates is the state of each file the document of a preset run holds,
// by path.
func presetStates(t *testing.T, out string) map[string]string {
	t.Helper()
	var doc struct {
		Data struct {
			Files []struct{ Path, State string }
		}
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("the document does not read: %v\n%s", err, out)
	}
	got := map[string]string{}
	for _, f := range doc.Data.Files {
		got[f.Path] = f.State
	}
	return got
}

// TestPresetJSONSaysWrittenOnlyForARunThatEndedDone: a dry run, and an apply
// that ends not ready, report the missing preset as differing and write
// nothing; the apply that ends done reports it written, and the file is there.
// Risk: a document that says a file was written in a run that wrote none.
func TestPresetJSONSaysWrittenOnlyForARunThatEndedDone(t *testing.T) {
	t.Parallel()
	dir, env := boundRepo(t), ruleEnv(t)
	servedBy(t, dir, env)
	file := presetOf(dir)
	if _, err := os.Stat(file); err == nil {
		t.Fatal("the fixture holds the preset file already")
	}
	states := func(r result) string {
		for p, s := range presetStates(t, r.stdout) {
			if strings.HasSuffix(p, presetFile) {
				return s
			}
		}
		return ""
	}
	if r := run(t, dir, env, "preset", "--json"); states(r) != "differs" {
		t.Errorf("a dry run: %q, want differs\n%s%s", states(r), r.stdout, r.stderr)
	}
	// the settings name no git, so the apply ends not ready after the check
	bare := map[string]string{}
	maps.Copy(bare, env)
	nogit := filepath.Join(filepath.Dir(env["GRAGAS_CONFIG"]), "nogit.json")
	filestest.WriteFile(t, nogit, []byte(`{"version": 1}`))
	bare["GRAGAS_CONFIG"] = nogit
	r := run(t, dir, bare, "preset", "--json", "--apply")
	if r.code != 4 || states(r) != "differs" {
		t.Errorf("an apply that ends not ready: exit %d, %q, want 4 and differs\n%s%s", r.code, states(r), r.stdout, r.stderr)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the not-ready run wrote the file")
	}
	if r := run(t, dir, env, "preset", "--json", "--apply"); r.code != 0 || states(r) != "written" {
		t.Errorf("the apply: exit %d, %q, want 0 and written\n%s%s", r.code, states(r), r.stdout, r.stderr)
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the apply left no file: %v", err)
	}
}

// presetFirsts is where each differing file of the document of a preset
// --check first differs, by path.
func presetFirsts(t *testing.T, out string) map[string]string {
	t.Helper()
	var doc struct {
		Data struct {
			Files []struct{ Path, First string }
		}
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("the document does not read: %v\n%s", err, out)
	}
	got := map[string]string{}
	for _, f := range doc.Data.Files {
		got[f.Path] = f.First
	}
	return got
}

// TestPresetCheckHoldsAMarkedFileAndNamesAHandWrittenTool: the
// stand-in's preset is copied once and asked for the mark. Untouched, the
// check ends done; edited while it carries the mark, it ends findings naming
// the first line that differs; with the mark removed it is the project's, named
// so and not counted as compared, and the check ends done. A bound tool no plugin serves ends the check not
// ready; listed in hand_written_presets, it is named as hand-written and the
// check ends done. Risk: a marked preset edited by hand passed as the
// project's, or the list read as leave to skip every tool.
func TestPresetCheckHoldsAMarkedFileAndNamesAHandWrittenTool(t *testing.T) {
	t.Parallel()
	dir, env := boundRepo(t), ruleEnv(t)
	servedBy(t, dir, env)
	if r := run(t, dir, env, "preset", "--apply"); r.code != 0 {
		t.Fatalf("preset --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := run(t, dir, env, "preset", "--check"); r.code != 0 || !strings.Contains(r.stdout, "none differs") {
		t.Fatalf("untouched: exit %d, want 0 and none differs\n%s%s", r.code, r.stdout, r.stderr)
	}
	file := presetOf(dir)
	made, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, file, append(made, "extra\n"...))
	r := run(t, dir, env, "preset", "--check", "--json")
	if first := presetFirsts(t, r.stdout); r.code != 1 || !strings.HasPrefix(first["presets/golangci-lint/"+presetFile], "line 3 is not one the book makes") {
		t.Errorf("edited and marked: exit %d, %q, want 1 and line 3 named\n%s%s", r.code, first, r.stdout, r.stderr)
	}
	_, body, _ := strings.Cut(string(made), "\n")
	filestest.WriteFile(t, file, []byte(body+"extra\n"))
	// the board wraps a long note, so the words are read with the lines joined
	if r := run(t, dir, env, "preset", "--check"); r.code != 0 ||
		!strings.Contains(strings.Join(strings.Fields(r.stdout), " "), "presets/golangci-lint/"+presetFile+": the project's (its mark removed), so not compared") ||
		!strings.Contains(r.stdout, "0 preset files compared, none differs") {
		t.Errorf("the mark removed: exit %d, want 0, the copy named as the project's and not counted as compared\n%s%s", r.code, r.stdout, r.stderr)
	}
	// a binding of a tool no plugin serves, written by hand beside the first
	edit(t, dir, rulesFile, `"run_point":"commit"}]`,
		`"run_point":"commit"},{"tool":"lint-h","target":"config","entry":"entry","value":"kept","severity":"warning","rung":1,"run_point":"commit"}]`)
	put(t, dir, map[string]string{"tools.jsonl": toolRows("golangci-lint", "lint-h")})
	if r := run(t, dir, env, "preset", "--check"); r.code != 4 || !strings.Contains(r.stdout, "lint-h") {
		t.Errorf("unlisted: exit %d, want 4 naming lint-h\n%s%s", r.code, r.stdout, r.stderr)
	}
	edit(t, dir, "tools.jsonl", `"hand_written_presets":false,"tool_id":"lint-h"`, `"hand_written_presets":true,"tool_id":"lint-h"`)
	if r := run(t, dir, env, "preset", "--check"); r.code != 0 || !strings.Contains(r.stdout, "lint-h: hand-written") {
		t.Errorf("listed: exit %d, want 0 naming lint-h as hand-written\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := run(t, dir, env, "preset", "--check", "--json"); r.code != 0 || !strings.Contains(r.stdout, `"hand_written": [
      "lint-h"
    ]`) {
		t.Errorf("listed, --json: exit %d, want 0 and hand_written [lint-h]\n%s%s\n%s", r.code, r.stdout, r.stderr, read(t, dir, "tools.jsonl"))
	}
}

// TestPresetMovesAnUpstreamListToANewerToolVersion: the rulebook's list of
// golangci-lint was read at 1.4.0; the tool here is 1.5.0 and knows two entries
// more. The plan names both, and the yes writes the list and one history line
// for it. Risk: a list moved with nothing said of what came, or with no record.
func TestPresetMovesAnUpstreamListToANewerToolVersion(t *testing.T) {
	t.Parallel()
	dir, env := boundRepo(t), ruleEnv(t)
	// The stand-in lists what a config or a tool's output says, and a list read
	// has neither, so this one is built to name three entries for it.
	const listed = `body, at, _, refused = sourceIn(b, "have", "stdout", "output")`
	module := configtest.StandinWasmChanged(t, "answer.go", listed, listed+`
	if body == "" {
		body = "errorlint\n-govet\n-unused\n"
	}`)
	serveModule(t, dir, func(args ...string) result { return run(t, dir, env, args...) },
		servedPlugin{"standin", "golangci-lint", `"entries", "build"`, `"delivery": "none", "extends": false`}, module)
	const list = "upstream/golangci-lint.flat.json"
	put(t, dir, map[string]string{list: `{"version":2,"tool":"golangci-lint","tool_version":"1.4.0","sets":[],"observed":["errorlint"]}` + "\n"})
	if !linterServed(t, dir, env) {
		return
	}

	const moved = "read from golangci-lint 1.4.0, now 1.5.0; 2 entries added: govet, unused; 0 entries gone"
	held := read(t, dir, list)
	plan := run(t, dir, env, "preset")
	// the board wraps a long note, so the words are read with the lines joined
	if said := strings.Join(strings.Fields(plan.stdout), " "); !strings.Contains(said, moved) {
		t.Errorf("the plan does not name what came: exit %d\n%s%s", plan.code, plan.stdout, plan.stderr)
	}
	if now := read(t, dir, list); now != held {
		t.Errorf("the plan wrote the list: %s", now)
	}
	if r := run(t, dir, env, "preset", "--apply"); r.code != 0 {
		t.Fatalf("the yes: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, want := range []string{`"1.5.0"`, `"govet"`, `"unused"`} {
		if now := read(t, dir, list); !strings.Contains(now, want) {
			t.Errorf("the list lacks %s: %s", want, now)
		}
	}
	history := read(t, dir, "history.jsonl")
	if n := strings.Count(history, `"kind":"preset-list"`); n != 1 || !strings.Contains(history, `"entity":"tool:golangci-lint"`) {
		t.Errorf("want one history line of the list, got %d:\n%s", n, history)
	}
}
