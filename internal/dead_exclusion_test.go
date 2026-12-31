package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestADeadExclusionFailsTheLint runs the repository's lint task over a planted module
// (class: a stale exclusion). golangci-lint names an exclusion that matched nothing and ends 0,
// so the task is what refuses it: red for a rule and for a path pattern that match nothing, green
// for the same config whose exclusions each spare the module's one finding, so the lint is running.
// The repository's own config must ask for the warning, or the task has nothing to read.
// Planted failure: the task's case on the warning taken out, and both dead plants are green.
func TestADeadExclusionFailsTheLint(t *testing.T) {
	t.Parallel()
	if !strings.Contains(lintConfig(t), "\n    warn-unused: true\n") {
		t.Error(".golangci.yml does not set warn-unused, so no dead exclusion is named")
	}
	const live = `version: "2"
linters:
  default: none
  enable:
    - forbidigo
  settings:
    forbidigo:
      forbid:
        - pattern: ^println$
  exclusions:
    warn-unused: true
    rules:
      - path: main\.go
        linters: [forbidigo]
`
	taskfile, err := os.ReadFile(filepath.Join(root, "Taskfile.yml"))
	if err != nil {
		t.Fatal(err)
	}
	tb := table(t)
	run := func(config string) (string, bool) {
		dir := writeModule(t, map[string]string{
			"Taskfile.yml":  string(taskfile),
			".golangci.yml": config,
			"go.mod":        "module " + tb.Module + "\n\ngo 1.23.0\n",
			"main.go":       "package main\n\nfunc main() { println() }\n",
			// The Taskfile's own variables read these two with sh, whatever task is run.
			"internal/journeys/smoke.txt":   "",
			"internal/journeys/goldens.txt": "",
		})
		return runTaskFrom(t, filepath.Join(dir, "Taskfile.yml"), "lint")
	}
	if out, ok := run(live); !ok {
		t.Fatalf("an exclusion that spares a finding is refused:\n%s", out)
	}
	for name, plant := range map[string]struct{ config, named string }{
		"a rule":         {live + "      - path: gone\\.go\n        linters: [forbidigo]\n", "gone"},
		"a path pattern": {live + "    paths:\n      - vanished\n", "vanished"},
	} {
		out, ok := run(plant.config)
		if ok || !strings.Contains(out, plant.named) || !strings.Contains(out, "matches nothing") {
			t.Errorf("%s that matches nothing gave ok=%v, want the task red and the exclusion named:\n%s", name, ok, out)
		}
	}
}
