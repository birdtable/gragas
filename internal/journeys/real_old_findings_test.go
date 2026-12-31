package journeys

import (
	"errors"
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
	// the small book of the folder projects: its one golangci-lint rule is
	// go.errors.1, errcheck, and each plugin it names has to build its preset
	source := builtSourceOf(t, env, placedBook())
	for _, name := range []string{"ast-grep", "golangci-lint", "markdownlint-cli2", "tsc"} {
		realApproved(t, source, plugins, name)
	}
	// the release carries the file the plugin builds, which init places
	ends(t, "preset in the book", run(t, source.book, env, "preset", "--apply"), 0, "done")
	commitAll(t, source.book, env)
	built := source.release(t, "")

	dir := newFolder(t)
	// the unchecked errors that errcheck reports, one a function
	program := func(findings int) string {
		text := "// Package main is the program.\npackage main\n\nimport \"os\"\n\nfunc main() {}\n"
		for i := range findings {
			text += "\nfunc gone" + strconv.Itoa(i) + "() { os.Remove(\"gone\") }\n"
		}
		return text
	}
	put(t, dir, map[string]string{
		"go.mod":  "module example.test/program\n\ngo 1.24\n",
		"main.go": program(12),
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [errcheck]\n" +
			"issues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n",
		".gitignore": "report.json\n",
	})
	ends(t, "init from the built release", run(t, dir, env, "init", "--kind", "project", "--rulebook", built.name,
		"--from", filepath.ToSlash(source.bare), "--version", built.version, "--tags", "part:go", "--publisher", "alex", "--apply"), 0, "done")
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
	holds("go.errors.1 main.go 12")
	baseline(12, "--check", 0, "no more findings than recorded")
	baseline(13, "--check", 1, "go.errors.1 in main.go: 12 recorded, 13 now")
	baseline(2, "--apply", 0, "done")
	holds("go.errors.1 main.go 2")
}
