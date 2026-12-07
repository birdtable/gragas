package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// lintBase is a preset base with one slot and the linters-enable mark.
const lintBase = "version: \"2\"\n# slot extra begin\n# slot extra end\nlinters:\n  enable:\n    - govet\n    # generated:linters:end\n"

// presetProject is a project whose pinned book holds a golangci-lint preset
// and a lint/project.yml that fills the slot extra.
func presetProject(t *testing.T, base string) string {
	t.Helper()
	book := projectBook()
	book["presets/golangci-lint/.golangci.yml"] = base
	dir := projectRepoOf(t, book, "rulebook: example\nsource: book\nparts: [go]\nformat: 1\n", "gate")
	p := filepath.Join(dir, "lint", "project.yml")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, p, []byte("extra: \"x: 1\"\n"))
	return dir
}

// TestPresetInAProjectWritesTheLintConfigAndCheckNamesTheFirstDifference: in
// a project, a dry run writes nothing, --apply writes .golangci.yml, --check
// ends 0 on it, and after a hand edit inside the slot and one outside it,
// --check ends 1 naming the line and where it lies.
// Risk: a project file that is not the join of the preset and lint/project.yml,
// or a check that passes a file that drifted.
func TestPresetInAProjectWritesTheLintConfigAndCheckNamesTheFirstDifference(t *testing.T) {
	t.Parallel()
	env, _ := folders(t)
	dir := presetProject(t, lintBase)
	file := filepath.Join(dir, ".golangci.yml")
	if r := run(t, dir, env, "preset"); r.code != 0 {
		t.Fatalf("dry run: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a dry run wrote the file")
	}
	if r := run(t, dir, env, "preset", "--check"); r.code != 1 {
		t.Errorf("check before the apply: exit %d, want 1\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := run(t, dir, env, "preset", "--apply"); r.code != 0 {
		t.Fatalf("apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "x: 1") {
		t.Errorf("the slot is not filled:\n%s", b)
	}
	if r := run(t, dir, env, "preset", "--check"); r.code != 0 {
		t.Errorf("check after the apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, tc := range []struct{ from, to, wants string }{
		{"x: 1", "x: 2", "slot extra"},
		{"version: \"2\"", "version: \"3\"", "outside every slot"},
	} {
		changed := strings.Replace(string(b), tc.from, tc.to, 1)
		filestest.WriteFile(t, file, []byte(changed))
		r := run(t, dir, env, "preset", "--check")
		if r.code != 1 || !strings.Contains(r.stdout+r.stderr, tc.wants) {
			t.Errorf("edit %q: exit %d, want 1 naming %q\n%s%s", tc.to, r.code, tc.wants, r.stdout, r.stderr)
		}
	}
}

// TestPresetInAProjectWhoseBookHoldsNoPresetEndsNotReady: a release without
// the golangci-lint preset file ends 4 and writes nothing.
// Risk: a project file written from nothing.
func TestPresetInAProjectWhoseBookHoldsNoPresetEndsNotReady(t *testing.T) {
	t.Parallel()
	env, _ := folders(t)
	dir := projectRepo(t, "gate")
	if r := run(t, dir, env, "preset", "--apply"); r.code != 4 {
		t.Errorf("exit %d, want 4\n%s%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".golangci.yml")); err == nil {
		t.Error("a file was written")
	}
}
