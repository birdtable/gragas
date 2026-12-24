package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// taskBound rewrites the one rung 0 binding the base part has, golangci-lint's
// errorlint, to hold the gate task, which check judges with no plugin, and
// moves its proof cell with it.
func taskBound(t *testing.T, s builtSource) {
	t.Helper()
	const (
		errs  = "core/base/rules/errors.jsonl"
		grid  = "proof/grid.json"
		tools = "tools.jsonl"
		last  = `{"description":"workflow-lint"`
	)
	write(t, s.book, tools, replaced(t, read(t, s.book, tools), last,
		`{"description":"task","hand_written_presets":false,"tool_id":"task"}`+"\n"+last, 1))
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), `"tool":"golangci-lint","target":"config","entry":"errorlint"`,
		`"tool":"task","target":"config","entry":"gate"`, 1))
	write(t, s.book, grid, replaced(t, read(t, s.book, grid), "base.errors.1/golangci-lint/errorlint", "base.errors.1/task/gate", 1))
	commitAll(t, s.book, s.env)
}

// judgedAlone takes out of the base part every binding of a tool check can't
// judge without a plugin, with its proof cell, so that a project on the release
// can end 0. It keeps task and review: an edit after it binds what that edit
// gives a plugin or a reader for.
func judgedAlone(t *testing.T, s builtSource) {
	t.Helper()
	const rules, grid = "core/base/rules", "proof/grid.json"
	kept := []string{"task", "review"}
	// sqlfluff keeps its row and loses its bindings, so its preset is no
	// longer one the rulebook writes by hand: a release refuses that.
	const catalog = "tools.jsonl"
	write(t, s.book, catalog, replaced(t, read(t, s.book, catalog),
		`"hand_written_presets":true,"tool_id":"sqlfluff"`, `"hand_written_presets":false,"tool_id":"sqlfluff"`, 1))
	bound := regexp.MustCompile(`"tool":"([^"]*)"`)
	files, err := os.ReadDir(filepath.Join(s.book, filepath.FromSlash(rules)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := rules + "/" + f.Name()
		lines := strings.SplitAfter(read(t, s.book, name), "\n")
		for i, line := range lines {
			head, bindings, found := strings.Cut(line, `,"bindings":[`)
			if !found {
				continue
			}
			tools := bound.FindAllStringSubmatch(bindings, -1)
			stay := 0
			for _, m := range tools {
				if slices.Contains(kept, m[1]) {
					stay++
				}
			}
			switch stay {
			case len(tools):
			case 0:
				// a pair is of a binding, so it goes with them
				head, _, _ = strings.Cut(head, `,"pairs":[`)
				lines[i] = head + "}\n"
			default:
				t.Fatalf("%s binds a tool to keep and one to drop in one rule: %s", name, line)
			}
		}
		write(t, s.book, name, strings.Join(lines, ""))
	}

	var proof map[string]any
	if err := json.Unmarshal([]byte(read(t, s.book, grid)), &proof); err != nil {
		t.Fatalf("read the proof grid: %v", err)
	}
	cells, ok := proof["cells"].([]any)
	if !ok {
		t.Fatal("the proof grid holds no list of cells")
	}
	proof["cells"] = slices.DeleteFunc(cells, func(c any) bool {
		cell, _ := c.(map[string]any)
		binding, _ := cell["binding"].(string)
		tool := strings.Split(binding+"//", "/")[1]
		return strings.HasPrefix(binding, "base.") && !slices.Contains(kept, tool)
	})
	body, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, s.book, grid, string(body)+"\n")
}

// gateTaskfile is a Taskfile that holds the task taskBound binds, and
// noGateTaskfile is one that does not.
const (
	gateTaskfile   = "version: '3'\ntasks:\n  gate: {cmds: [echo]}\n"
	noGateTaskfile = "version: '3'\ntasks:\n  lint: {cmds: [echo]}\n"
)

// builtProject is a project that init pinned to one release of the base
// fixture, as gragas release built it and release tag published it, its book
// edited by each of edits.
func builtProject(t *testing.T, edits ...func(*testing.T, builtSource)) (dir string, env map[string]string) {
	t.Helper()
	env = ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	taskBound(t, source)
	judgedAlone(t, source)
	commitAll(t, source.book, env)
	for _, edit := range edits {
		edit(t, source)
	}
	built := source.release(t, "")
	dir = newFolder(t)
	ends(t, "init from the built release", run(t, dir, env, "init", "--kind", "project", "--rulebook", built.name,
		"--from", filepath.ToSlash(source.bare), "--version", built.version, "--parts", "base", "--publisher", "alex", "--apply"), 0, "done")
	write(t, dir, "Taskfile.yml", gateTaskfile)
	return dir, env
}

// TestEveryProjectCommandReadsABuiltRelease: on one release made by gragas
// release, the project's commands each read the release from its bundle, and
// check then finds a breach put into the project.
// Risk: a command that reads a built release as a source rulebook ends not
// ready right after init, and a check that ends done on it judges nothing.
func TestEveryProjectCommandReadsABuiltRelease(t *testing.T) {
	t.Parallel()
	dir, env := builtProject(t)
	// check says so itself where no package name leads to an installed build.
	ends(t, "check after init", run(t, dir, env, "check"), 0, "done", "no-build-installed")
	ends(t, "check with no breach", run(t, dir, env, "check"), 0, "done")
	// status names a rule on the screen only where nothing holds it
	ends(t, "status", run(t, dir, env, "status", "--json"), 0, "base.errors.1")
	// the bundle names where the parent is fetched from, so explain asks for it
	// by name and says it is not fetched; no journey can fetch an https:// address
	ends(t, "explain", run(t, dir, env, "explain", "base.errors.1"), 4, "not ready", "fixture-parent 0.9.0", "does not fetch")
	ends(t, "tools", run(t, dir, env, "tools"), 4, "not ready", "fixture-parent 0.9.0", "does not fetch")
	for _, name := range []string{"check", "status", "explain", "tools", "coverage"} {
		if r := run(t, dir, env, name); strings.Contains(flat(r.stdout+r.stderr), "gragas fetch") {
			t.Errorf("%s names gragas fetch, which fetches no parent in a project:\n%s%s", name, r.stdout, r.stderr)
		}
	}
	ends(t, "coverage", run(t, dir, env, "coverage"), 0, "done")
	// the release places no file in a project, and preset says so once it is read
	ends(t, "preset", run(t, dir, env, "preset"), 4, "not ready", "places no file in a project")
	ends(t, "waive", run(t, dir, env, "waive", "base.errors.1", "--path", "internal/legacy", "--reason", "the code is moving",
		"--waiver-kind", "planned-fix", "--waiver-owner", "team-a", "--expiry", "2099-12-31", "--apply"), 0, "done")
	ends(t, "baseline", run(t, dir, env, "baseline", "legacy-errors", "--rule", "base.errors.1", "--tool", "linter",
		"--count", "12", "--baseline-owner", "team-a", "--zero-by", "2099-12-31", "--apply"), 0, "done")

	write(t, dir, "Taskfile.yml", noGateTaskfile)
	ends(t, "check of the breach", run(t, dir, env, "check"), 1, "tool-config", "base.errors.1")
}
