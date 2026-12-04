package internal

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// goldenUpdateFile is the one workflow that passes -update: a person dispatches it, and it writes
// the goldens of one test and uploads them for that person to read and commit.
const goldenUpdateFile = ".github/workflows/golden-update.yml"

// goldenUpdatePushes is a command that pushes or reaches the remote, as a word of a script: at a line's start or after
// a space, a shell operator, a backtick or a path's /, so a message such as "through a link" is not gh.
var goldenUpdatePushes = regexp.MustCompile(`(?m)(?:^|[\s;&|(/` + "`" + `])(git\s+(?:push|remote|config)|gh)(?:[\s;&|)` + "`" + `]|$)`)

type goldenUpdateStep struct {
	Name string         `json:"name"`
	Uses string         `json:"uses"`
	With map[string]any `json:"with"`
	Env  map[string]any `json:"env"`
	Run  string         `json:"run"`
}

type goldenUpdateWorkflow struct {
	On          map[string]any    `json:"on"`
	Permissions map[string]string `json:"permissions"`
	Jobs        map[string]struct {
		Permissions map[string]string  `json:"permissions"`
		Steps       []goldenUpdateStep `json:"steps"`
	} `json:"jobs"`
}

// TestTheGoldenUpdateWorkflowPushesNothing: golden-update.yml runs by dispatch alone, reads the
// repository and writes nothing to it, its checkout keeps no credential and no step pushes, so a
// push from it fails; it passes -update to go test, and no other workflow passes it, since no gate
// does. No input is pasted into a script, and the copy into the artifact, which anyone signed in
// can read, refuses a symlink and a path outside the checkout and follows no link. Risk: a
// workflow that rewrites goldens and commits them, so a gate passes the goldens it just wrote, or
// that uploads a file of the runner through a link. Planted failures: each is judged unsound.
func TestTheGoldenUpdateWorkflowPushesNothing(t *testing.T) {
	text := read(t, goldenUpdateFile)
	for _, p := range goldenUpdateProblems(text) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, old, new string }{
		{"the job's token writes contents", "    permissions:\n      contents: read\n", "    permissions:\n      contents: write\n"},
		{"the workflow's token writes contents", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: write\n"},
		{"the token gains another permission", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: read\n  pull-requests: write\n"},
		{"the checkout keeps its credential", "          persist-credentials: false\n", "          persist-credentials: true\n"},
		{"a step pushes", `run: go test -count=1 -run "$PATTERN" "$PKG" -update`, "run: |\n          go test -count=1 -run \"$PATTERN\" \"$PKG\" -update\n          git push origin HEAD"},
		{"a step runs gh", `run: go test -count=1 -run "$PATTERN" "$PKG" -update`, "run: |\n          go test -count=1 -run \"$PATTERN\" \"$PKG\" -update\n          gh pr list"},
		{"a step runs gh in backticks", `run: go test -count=1 -run "$PATTERN" "$PKG" -update`, "run: |\n          go test -count=1 -run \"$PATTERN\" \"$PKG\" -update\n          n=`gh pr list`"},
		{"a step runs gh by its path", `run: go test -count=1 -run "$PATTERN" "$PKG" -update`, "run: |\n          go test -count=1 -run \"$PATTERN\" \"$PKG\" -update\n          /usr/bin/gh pr list"},
		{"a step reads a secret", `          PKG: ${{ inputs.package }}` + "\n          PATTERN", `          PKG: ${{ inputs.package }}` + "\n          TOKEN: ${{ secrets.GITHUB_TOKEN }}\n          PATTERN"},
		{"a push runs it", "on:\n  workflow_dispatch:\n", "on:\n  push:\n  workflow_dispatch:\n"},
		{"go test runs without -update", `"$PKG" -update`, `"$PKG"`},
		{"an input is pasted into a script", `-run "$PATTERN" "$PKG" -update`, `-run "${{ inputs.pattern }}" "$PKG" -update`},
		{"the copy follows a link", "cp --no-dereference --preserve=mode,timestamps", "cp -p"},
		{"a symlink is not refused", `if [ -L "$f" ]; then`, `if false; then`},
		{"a path outside the checkout is not refused", `if [ "$(realpath -m -- "$f")" != "$top/$f" ]; then`, `if false; then`},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, goldenUpdateFile, plant.old)
			continue
		}
		if len(goldenUpdateProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
	// A word that only holds gh or git push is no command: each of these is judged sound.
	for _, sound := range []string{"echo \"$f is reached through a link\"", "echo \"a sigh, then a git pushover\""} {
		planted := strings.Replace(text, `run: go test -count=1 -run "$PATTERN" "$PKG" -update`, "run: |\n          go test -count=1 -run \"$PATTERN\" \"$PKG\" -update\n          "+sound, 1)
		if planted == text {
			t.Fatalf("%s holds no go test step to add %q to", goldenUpdateFile, sound)
		}
		if p := goldenUpdateProblems(planted); len(p) != 0 {
			t.Errorf("the message %q is judged a command: %v", sound, p)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := ".github/workflows/" + e.Name()
		if name != goldenUpdateFile && strings.Contains(read(t, name), "-update") {
			t.Errorf("%s names -update: only %s, which no gate runs, may", name, goldenUpdateFile)
		}
	}
}

// goldenUpdateProblems is what is wrong with the text of golden-update.yml.
func goldenUpdateProblems(text string) []string {
	doc, err := ordered.ParseTextKeys([]byte(text))
	if err != nil {
		return []string{err.Error()}
	}
	var w goldenUpdateWorkflow
	if err := json.Unmarshal([]byte(ordered.JSON(doc, 0)), &w); err != nil {
		return []string{err.Error()}
	}
	var out []string
	readOnly := func(where string, p map[string]string) {
		if len(p) != 1 || p["contents"] != "read" {
			out = append(out, where+"'s permissions are "+fmt.Sprint(p)+", not contents: read alone")
		}
	}
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "it runs on "+strings.Join(keys, ", ")+", not by dispatch alone")
	}
	readOnly("the workflow", w.Permissions)
	if len(w.Jobs) == 0 {
		out = append(out, "it has no job")
	}
	update := 0
	for name, job := range w.Jobs {
		readOnly("job "+name, job.Permissions)
		for _, s := range job.Steps {
			if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
				out = append(out, "job "+name+"'s checkout keeps its credential: persist-credentials is not false")
			}
			for _, m := range goldenUpdatePushes.FindAllStringSubmatch(s.Run, -1) {
				out = append(out, "step "+s.Name+" runs "+m[1])
			}
			for k, v := range s.Env {
				if vs, ok := v.(string); ok && strings.Contains(vs, "secrets.") {
					out = append(out, "step "+s.Name+" reads a secret into "+k)
				}
			}
			for _, v := range s.With {
				if vs, ok := v.(string); ok && strings.Contains(vs, "secrets.") {
					out = append(out, "step "+s.Name+" hands an action a secret")
				}
			}
			if strings.Contains(s.Run, "${{") {
				out = append(out, "step "+s.Name+" pastes an expression into its script: an input reaches a step through its env alone")
			}
			if strings.Contains(s.Run, "cp ") && (!strings.Contains(s.Run, "cp --no-dereference ") || !strings.Contains(s.Run, `[ -L "$f" ]`) || !strings.Contains(s.Run, `if [ "$(realpath -m -- "$f")" != "$top/$f" ]; then`)) {
				out = append(out, "step "+s.Name+" copies a golden without refusing a symlink and a path outside the checkout and without --no-dereference: the artifact is public")
			}
			if strings.Contains(s.Run, "go test") && strings.Contains(s.Run, "-update") {
				update++
			}
		}
	}
	if update != 1 {
		out = append(out, "no one step runs go test with -update")
	}
	return out
}
