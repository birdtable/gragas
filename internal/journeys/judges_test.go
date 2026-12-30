package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The built binary asks for no line of a tool while no file matches its
// wiring.judges: init prints no run line and check says why. One file, and
// check asks. Risk: a command whose own world lists no files asks for every
// line, and the member does nothing.
func TestInitAndCheckAskForNoLineOfAToolWithNothingToJudge(t *testing.T) {
	t.Parallel()
	// the run line holds the setting's words, or check asks for another step;
	// a rule of gragas's own with no tracked file says "nothing to judge" too
	const line, why = "golangci-lint run --config .gragas/presets/golangci-lint/" + presetFile, "it has nothing to judge here"
	const setting = "setting golangci-lint"
	env := ruleEnv(t)
	source := newBuiltSource(t, env)
	wiring := placedWiring + `, "wiring": {"judges": ["*.lint"], "run_line": "` + line + `"}`
	servePresetsWired(t, source.book, func(args ...string) result { return run(t, source.book, env, args...) }, "golangci-lint", wiring)
	commitAll(t, source.book, env)
	built := source.release(t, "")
	dir := newFolder(t)
	if err := os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, filepath.FromSlash(".github/workflows/ci.yml"), "on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n")
	args := append(source.initArgs(built), "--tools", "golangci-lint", "--apply")
	if r := run(t, dir, env, args...); r.code != 0 || strings.Contains(flat(r.stdout), line) || strings.Contains(flat(r.stdout), setting) {
		t.Errorf("init with nothing to judge: exit %d, want no run line and no setting\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := run(t, dir, env, "check"); !strings.Contains(flat(r.stdout), why) || strings.Contains(flat(r.stdout), line) {
		t.Errorf("check with nothing to judge: exit %d, want the reason and no line\n%s%s", r.code, r.stdout, r.stderr)
	}
	write(t, dir, "a.lint", "x\n")
	// the table for a person wraps a line this long inside a word, so the
	// document is read
	if r := run(t, dir, env, "check", "--json"); strings.Contains(flat(r.stdout), why) || !strings.Contains(flat(r.stdout), line) {
		t.Errorf("check with one file: exit %d, want the line asked for\n%s%s", r.code, r.stdout, r.stderr)
	}
}
