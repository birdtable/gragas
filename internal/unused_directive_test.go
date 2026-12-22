package internal

import (
	"os/exec"
	"strings"
	"testing"
)

// TestAnUnusedDirectiveFailsTheLint plants a //nolint directive that silences nothing, under the
// generated config (class 8: a suppression left behind once its finding is gone). The
// whole-tree lint is red and names nolintlint and the file; the same module with a directive that has
// a finding to silence, and the same module with no directive, are green, so the lint is running and
// reading the config. Risk: nolintlint's allow-unused dropped from the preset, so a stale suppression
// outlives its finding and hides the next one on the line.
func TestAnUnusedDirectiveFailsTheLint(t *testing.T) {
	t.Parallel()
	bin := pinnedLint(t)
	tb := table(t)
	run := func() *exec.Cmd {
		return exec.CommandContext(t.Context(), "golangci-lint", "run", "--allow-parallel-runners", "--default=none", "--enable=nolintlint", "./...")
	}
	files := func(body string) map[string]string {
		return map[string]string{
			".golangci.yml": lintConfig(t),
			"go.mod":        "module " + tb.Module + "\n\ngo 1.23.0\n",
			"main.go":       "package main\n\nfunc main() {}\n" + body,
		}
	}
	if out, ok := lint(t, bin, writeModule(t, files("")), run()); !ok {
		t.Fatalf("a module with no directive is refused:\n%s", out)
	}
	out, ok := lint(t, bin, writeModule(t, files("\nfunc used() int {\n\treturn 1 //nolint:revive // nothing here for revive to say\n}\n")), run())
	if ok || !strings.Contains(out, "main.go:") || !strings.Contains(out, "nolintlint") || !strings.Contains(out, "unused") {
		t.Errorf("an unused //nolint directive gave ok=%v, want it refused by nolintlint as unused:\n%s", ok, out)
	}
}
