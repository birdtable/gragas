package journeys

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-proc/sandbox"
	"github.com/birdtable/go-testkit/fake"
)

// ownPreset is the project's own file beside the placed preset.
const ownPreset = ".gragas/presets/golangci-lint/project.conf"

// A reply is an answer typed once the terminal asks what holds asked.
type reply struct{ asked, answer string }

// answeredAt runs gragas at a terminal, types each reply once its question
// shows, and wants the run to end 0. Each reply is a step of its own, with a
// step's bound, and the exit has the end's. It answers the screens its
// questions showed on, with the spaces left out.
func answeredAt(t *testing.T, dir string, env map[string]string, replies []reply, args ...string) string {
	t.Helper()
	cmd := command(t, dir, env, args...)
	cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	p, err := startPty(t.Context(), cmd, 200, ptyRows)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	// a screen wraps a long question, so the spaces are left out of both
	joined := func(s string) string { return strings.Join(strings.Fields(s), "") }
	asScreen := func(screen string) string { return screen }
	var shown strings.Builder
	steps := make([]ptyStep, 0, len(replies))
	for _, r := range replies {
		steps = append(steps, ptyStep{send: r.answer + "\r", until: func(screen string) string {
			if strings.Contains(joined(screen), joined(r.asked)) {
				shown.WriteString(joined(screen))
				return ""
			}
			return "gragas " + strings.Join(args, " ") + " asks nothing with " + strconv.Quote(r.asked)
		}})
	}
	stepThrough(t, p, asScreen, steps, func(ptyStep, string) {})
	if code := waitEnd(t, p, asScreen); code != 0 {
		t.Fatalf("gragas %s ends %d at the terminal", strings.Join(args, " "), code)
	}
	return shown.String()
}

// TestASkipAndAnOwnFileHoldThroughUpgradeAndAFreshCopy: the pin's skip for one
// folder and the project's own file stay as they were through an upgrade and a
// fresh copy of a changed built file, the own file byte for byte. A changed
// built file is replaced only with the option and a yes. Risk: a command that
// writes the preset again takes the project's own words with it.
func TestASkipAndAnOwnFileHoldThroughUpgradeAndAFreshCopy(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	first := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init", run(t, dir, env, append(source.initGoArgs(first), "--tags", "kind:service", "--apply")...), 0, "done")
	skipping(t, dir, "base.errors.1")
	put(t, dir, map[string]string{"internal/legacy/old.go": "package legacy\n"})
	const own = "# a line of my own\nmyown\n"
	write(t, dir, ownPreset, own)
	commitAll(t, dir, env)

	source.moveOn(t, "2.0.0")
	source.release(t, first.folder)
	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--apply"), 0, "done")
	held := func(after string) {
		t.Helper()
		if got := read(t, dir, ownPreset); got != own {
			t.Errorf("%s the project's own file is %q, want %q", after, got, own)
		}
		if pin := read(t, dir, filepath.Join(".gragas", "pin.json")); !strings.Contains(pin, `"rule":"base.errors.1","in":["internal/legacy"]`) {
			t.Errorf("%s the pin holds the skip no more:\n%s", after, pin)
		}
	}
	held("after the upgrade")

	built := read(t, dir, placedPreset)
	changed := built + "changed-by-hand\n"
	write(t, dir, placedPreset, changed)
	ends(t, "preset --apply over a changed built file", run(t, dir, env, "preset", "--apply"), 5, "changed-by-hand")
	ends(t, "preset --fresh with no terminal", run(t, dir, env, "preset", "--fresh"), 6, "only after a yes at a terminal")
	if got := read(t, dir, placedPreset); got != changed {
		t.Fatalf("a run with no yes replaced the changed file:\n%s", got)
	}
	answeredAt(t, dir, env, []reply{{"apply?", "y"}}, "preset", "--fresh")
	if got := read(t, dir, placedPreset); got != built {
		t.Errorf("the fresh copy is\n%s\nwant\n%s", got, built)
	}
	held("after the fresh copy")
}

// judgedByStandin binds base.errors.1 to golangci-lint again, at the target the
// stand-in plugin serves, and ships that plugin, which reads, builds and
// compares, so that check can end 0 on a release with a placed preset.
func judgedByStandin(t *testing.T, s builtSource) {
	t.Helper()
	judgedProviding(t, s, `"entries", "build", "compare"`)
}

// judgedProviding is judgedByStandin with a plugin whose operations are
// provides, as its manifest lists them.
func judgedProviding(t *testing.T, s builtSource, provides string) {
	t.Helper()
	const errs, grid = "core/base/rules/errors.jsonl", "proof/grid.json"
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), `"tool":"task","target":"config","entry":"gate"`,
		`"tool":"golangci-lint","target":"source","entry":"errorlint"`, 1))
	write(t, s.book, grid, replaced(t, read(t, s.book, grid), "base.errors.1/task/gate", "base.errors.1/golangci-lint/errorlint", 1))
	servePresetsProviding(t, s.book, func(args ...string) result { return run(t, s.book, s.env, args...) },
		"golangci-lint", provides, placedWiring)
}

// linterServed gives check what it needs to read a config by the plugin of
// golangci-lint: the network block, and a program outside the project that says
// a version the plugin takes. It answers false on a system that has no block,
// where check cannot end done.
func linterServed(t *testing.T, dir string, env map[string]string) bool {
	t.Helper()
	const version = "1.5.0"
	program := fake.Program(t, filestest.Private(t), "golangci-lint", fake.Out("golangci-lint has version "+version+"\n"), fake.Exit(0))
	addSettings(t, env["GRAGAS_CONFIG"], map[string]any{
		"sandbox":    "netblock",
		"tool-paths": map[string]any{rootName(t, dir): map[string]string{"golangci-lint@" + version: program}},
	})
	block, err := sandbox.Check(sandbox.Folders{}, "")
	if errors.Is(err, sandbox.ErrNoSystem) {
		return false
	}
	if err != nil || !block.Network {
		t.Fatalf("sandbox.Check: %+v, %v, want a block that closes the network", block, err)
	}
	return true
}

// secondLinted gives base.errors.2, which judgedAlone left with no binding,
// one to golangci-lint at warning, so that the built config has a line a
// project can make stricter. It makes the rule active, so that a difference of
// it is one check counts.
func secondLinted(t *testing.T, s builtSource) {
	t.Helper()
	const errs = "core/base/rules/errors.jsonl"
	lines := strings.Split(strings.TrimSuffix(read(t, s.book, errs), "\n"), "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, `"id":"base.errors.2"`) })
	if i < 0 || strings.Contains(lines[i], `"bindings"`) {
		t.Fatalf("want base.errors.2 with no binding:\n%s", strings.Join(lines, "\n"))
	}
	lines[i] = replaced(t, lines[i], `"status":"trial"`, `"status":"active","review_by":"2027-03-01"`, 1)
	lines[i] = strings.TrimSuffix(lines[i], "}") + `,"bindings":[{"tool":"golangci-lint","target":"source","entry":"nilerr","severity":"warning","rung":1,"run_point":"commit"}]}`
	write(t, s.book, errs, strings.Join(lines, "\n")+"\n")
}

// TestAKeptLineIsAppliedAndCheckEndsDone: a project with a weaker, a stricter
// and an extra line of its own is asked about the weaker one only, keeps it for
// good, applies, and check ends 0 with the files for agents in place. Risk: a
// kept line writes the pin and leaves what is made from the pin as it was, or
// a stricter line of the project is a finding.
func TestAKeptLineIsAppliedAndCheckEndsDone(t *testing.T) {
	t.Parallel()
	env, _, _, dir := initOnBuiltRelease(t, harnessAdded, secondLinted, judgedByStandin)
	// init prints a workflow for a project with no CI, and check ends 0 once the
	// project has it and the linter's step beside it
	put(t, dir, map[string]string{".github/workflows/gragas.yml": "on:\n  pull_request:\n  merge_group:\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n" +
		"      - run: golangci-lint --config .gragas/presets/golangci-lint/" + presetFile + "\n"})
	if !linterServed(t, dir, env) {
		ends(t, "with no block", run(t, dir, env, "check"), 4, "golangci-lint rules were not checked")
		return
	}
	// the line init prints, followed to the letter
	gitIn(t, dir, env, "add", "--", ".gragas/presets")
	// the first check that reads the linter records the tool it found in
	// state.json; the next one has nothing new to write
	ends(t, "check after init", run(t, dir, env, "check"), 0, "done")
	checked(t, dir, env, "once more after init")
	commitAll(t, dir, env)
	asPlanned(t, dir, env, "init --agents", "init", "--agents", moveHarness)
	if built := read(t, dir, placedPreset); !strings.Contains(built, "\nnilerr warning\n") {
		t.Fatalf("the built config has no line to be stricter than:\n%s", built)
	}
	const own = "-errorlint\nnilerr\nmyown\n"
	put(t, dir, map[string]string{ownPreset: own})
	commitAll(t, dir, env)

	answeredAt(t, dir, env, []reply{
		{"follow the rule, keep your line for good", "keep"},
		{"why, in one sentence?", "our line is the one this project wants"},
		{"apply?", "y"},
	}, "preset")
	if pin := read(t, dir, filepath.Join(".gragas", "pin.json")); strings.Count(pin, `"rule":`) != 1 || !strings.Contains(pin, `"rule": "base.errors.1"`) {
		t.Errorf("want one skip, of the rule the weaker line is behind:\n%s", pin)
	}
	if got := read(t, dir, ownPreset); got != own {
		t.Errorf("the project's own file is %q, want %q", got, own)
	}
	// preset writes the pin; the files for agents are made from it, and preset
	// names the command that writes them anew, which has nothing to write
	// where no file names the kept rule
	ends(t, "init --agents again", run(t, dir, env, "init", "--agents", moveHarness, "--apply"), 0, "")
	checked(t, dir, env, "after a kept line was applied")
}
