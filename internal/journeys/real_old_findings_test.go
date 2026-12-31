package journeys

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestRealPluginsGolangciLintOldFindingsAreRecorded: a Go program with a
// golangci-lint file of its own, on a release with the real golangci-lint
// plugin. The report the program's own run writes is recorded with one yes;
// one finding more fails baseline --check, and ten fewer make the record
// smaller.
// Risk: the plugin reads the report the real linter writes otherwise than a
// stand-in's, so old findings are not recorded or new ones pass as old.
func TestRealPluginsGolangciLintOldFindingsAreRecorded(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	lint := realLinter(t, "golangci-lint")
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	taskBound(t, source)
	judgedAlone(t, source)
	goRulesUnbound(t, source)
	const errs, bound = "core/base/rules/errors.jsonl", `{"tool":"task","target":"config","entry":"gate"`
	write(t, source.book, errs, replaced(t, read(t, source.book, errs), bound,
		`{"tool":"golangci-lint","target":"config","entry":"errorlint","value":true,"severity":"error","rung":0,"run_point":"edit"},`+bound, 1))
	realApproved(t, source, plugins, "golangci-lint")
	// the release carries the file the plugin builds, which init places
	ends(t, "preset in the book", run(t, source.book, env, "preset", "--apply"), 0, "done")
	commitAll(t, source.book, env)
	built := source.release(t, "")

	dir := newFolder(t)
	// the comparisons that errorlint reports, one a function
	program := func(findings int) string {
		text := "// Package main is the program.\npackage main\n\nimport \"errors\"\n\nvar errGone = errors.New(\"gone\")\n\nfunc main() {}\n"
		for i := range findings {
			text += "\nfunc gone" + strconv.Itoa(i) + "(err error) bool { return err == errGone }\n"
		}
		return text
	}
	put(t, dir, map[string]string{
		"go.mod":  "module example.test/program\n\ngo 1.24\n",
		"main.go": program(12),
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [errorlint]\n" +
			"issues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n",
		".gitignore": "report.json\n",
	})
	ends(t, "init from the built release", run(t, dir, env, "init", "--kind", "project", "--rulebook", built.name,
		"--from", filepath.ToSlash(source.bare), "--version", built.version, "--tags", "part:base", "--publisher", "alex", "--apply"), 0, "done")
	write(t, dir, "Taskfile.yml", gateTaskfile)
	commitAll(t, dir, env)

	// the program's own run over its own file, which ends 1 where it reports
	baseline := func(findings int, flag string, code int, says ...string) {
		t.Helper()
		write(t, dir, "main.go", program(findings))
		c := exec.CommandContext(t.Context(), lint, "run", "--config", ".golangci.yml", "--output.json.path", "report.json")
		c.Dir = dir
		out, err := c.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			t.Fatalf("golangci-lint run: %v\n%s", err, out)
		}
		args := []string{"baseline", "report.json", "--tool", "golangci-lint"}
		if flag != "" {
			args = append(args, flag)
		}
		ends(t, strings.Join(args, " ")+" over "+strconv.Itoa(findings), run(t, dir, env, args...), code, says...)
	}
	holds := func(want string) {
		t.Helper()
		if got := recordedFindings(t, dir); !slices.Equal(got, []string{want}) {
			t.Fatalf("the record holds %q, want %q", got, want)
		}
	}

	baseline(12, "--apply", 0, "recorded 12 findings")
	holds("base.errors.1 main.go 12")
	baseline(12, "--check", 0, "no more findings than recorded")
	baseline(13, "--check", 1, "base.errors.1 in main.go: 12 recorded, 13 now")
	baseline(2, "--apply", 0, "done")
	holds("base.errors.1 main.go 2")
}

// goRulesUnbound takes every binding out of the fixture's Go rules, with their
// proof cells, as judgedAlone does for the base part: one of them names
// staticcheck.SA4006, which is no linter the real golangci-lint plugin can
// enable.
func goRulesUnbound(t *testing.T, s builtSource) {
	t.Helper()
	const rules, grid = "language/go/rules", "proof/grid.json"
	files, err := os.ReadDir(filepath.Join(s.book, filepath.FromSlash(rules)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := rules + "/" + f.Name()
		lines := strings.SplitAfter(read(t, s.book, name), "\n")
		for i, line := range lines {
			if head, _, found := strings.Cut(line, `,"bindings":[`); found {
				// a pair is of a binding, so it goes with them
				head, _, _ = strings.Cut(head, `,"pairs":[`)
				lines[i] = head + "}\n"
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
		return strings.HasPrefix(binding, "go.")
	})
	body, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, s.book, grid, string(body)+"\n")
}
