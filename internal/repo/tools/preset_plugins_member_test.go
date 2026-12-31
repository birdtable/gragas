package tools

// The plants of the generated-presets member: it holds the
// presets through the plugins tools.yaml pins, each approved by its pin in a
// state folder the member makes for its run. A clean copy of the files it
// reads is green: golangci-lint is approved and served, and its one file is
// the committed one. Each plant below is red, naming what is wrong: a pin
// whose digest is not the lock's, one byte of the committed bundle changed,
// and no lock, each before preset --check runs; the preset file the plugin
// makes taken away, and a line of it edited under the mark, by preset
// --check; and a line edited with the mark removed, by the member, after it.
//
// The member reads preset --check's report under --json and skips the preset
// of a pinned plugin whose tool the report does not list, naming it.
// Of the three plants,
// "a bound tool with its file missing is red" and "a bound tool with its mark
// removed and a line edited is red" are the two golangci-lint rows below, over
// the real plugin; "an unbound pinned plugin with no file passes and is named"
// needs a second released plugin no rule binds, which this tree does not pin
// yet, so it is cmd/gragas-dev's TestAPinnedPluginNoRuleBindsIsSkippedAndNamed,
// with the other two beside it.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// pluginPresetCopy is a copy of the files generated-presets reads: tools.yaml, the
// plugins, the presets, the pin and the release it names, placed in the copy's
// own releases folder as task tools places it, wherever the root's releases
// folder is (pinned.Folder); the tree holds no book of its own.
func pluginPresetCopy(t *testing.T) string {
	t.Helper()
	dir := testenv.TempDir(t)
	rels, err := pinned.Folder(root, configtest.Inherited())
	if err != nil {
		t.Fatal(err)
	}
	rel, err := pinned.BookIn(root, rels)
	if err != nil {
		t.Fatal(err)
	}
	release, err := filepath.Rel(rels, rel.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"plugins", "presets"} {
		copyTree(t, d, dir)
	}
	repotest.CopyTree(t, rels, filepath.ToSlash(release), filepath.Join(dir, filepath.FromSlash(pinned.Releases)))
	for _, f := range []string{"tools.yaml", pinned.PinFile, pinned.FingerprintFile} {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// memberCallLimit is the time limit of one plugin call the gragas each run
// builds holds, in place of the product's limit, which is a wall-clock figure
// (internal/host/plugin TimeLimit). These runs are the member's behaviour,
// not the limit's: TestWorldsHostHoldsACallToTheProductsTimeLimit and the
// host's own rows hold the limit. On hosted runners, with go test running the
// packages at once, a whole run of the member here, its gragas build, the
// approval, the module's compile and the one golangci-lint preset call, took
// 36.91 to 64.88 s where it passed and 45.81 to 99.13 s where the call went
// over 5 s, on ubuntu, macos-latest and macos-26-intel. On macos-26-intel
// a later run's gragas preset --check alone was still running at 2m18.29 s
// when the 3m task timeout it then had cut it, about 42 s of build and
// approval before it, so the subtest was red at 195.44 s on the cut, not
// on the presets. Four minutes holds the slowest pool's call with room, and
// stays inside the member's own 6m task timeout, which holds the build, the
// approval and a call at the limit, so a call that never ends is still red.
const memberCallLimit = "4m0s"

// presetRun runs generated-presets over dir, its plugin calls held to
// memberCallLimit.
func presetRun(t *testing.T, dir string) (string, bool) {
	t.Helper()
	return runTask(t, "generated-presets", "PRESET_ROOT="+filepath.ToSlash(dir), "CALL_LIMIT="+memberCallLimit)
}

// plantedPresetRun runs generated-presets over dir with the file rel changed by plant,
// and puts the file back after.
func plantedPresetRun(t *testing.T, m member, dir, rel string, plant func([]byte) []byte) (string, bool) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, plant(append([]byte(nil), b...)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Error(err)
		}
	})
	return m.run(t, dir)
}

// member is the generated-presets member's program and the gragas it runs,
// each built once for every plant: the plants run preset-plugins over their
// copies in place of the task, whose gate-build and build of gragas would be
// made again for each. The clean copy alone runs the task end to end.
type member struct {
	gate   func(ctx context.Context) *exec.Cmd // the built gragas-dev, with no argument yet
	gragas string
}

// builtMember builds gragas-dev and gragas from the root's module, as the
// member's own build would with CALL_LIMIT set: gragas stamped with
// memberCallLimit, into folders of this test.
func builtMember(t *testing.T) member {
	t.Helper()
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	gragas := filepath.Join(testenv.TempDir(t), "gragas"+goEXE(t))
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath")
	build.Args = append(build.Args, "-ldflags=-X main.callLimit="+memberCallLimit, "-o", gragas, "./cmd/gragas")
	build.Dir, build.Env = abs, configtest.Inherited()
	if msg, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build gragas: %v\n%s", err, msg)
	}
	gate := gateBinary(t, abs)
	return member{gate: func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, gate) }, gragas: gragas}
}

// run is preset-plugins over dir with the built gragas, its plugin calls held
// to the memberCallLimit it was stamped with: its output and whether it passed.
func (m member) run(t *testing.T, dir string) (string, bool) {
	t.Helper()
	cmd := m.gate(t.Context())
	cmd.Args = append(cmd.Args, "preset-plugins", "-gragas", m.gragas, "-call-limit", memberCallLimit, "-C", dir)
	cmd.Env = configtest.Inherited()
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// flipLast changes the last byte of b to another.
func flipLast(b []byte) []byte {
	if len(b) > 0 {
		b[len(b)-1] ^= 0x01
	}
	return b
}

// heldLeftOut is the member off GitHub Actions. It approves plugins, so it runs
// there alone: anywhere else the plants have nothing to be red on, and the test
// holds that a clean copy says the step is left out and ends 0. It is false on
// GitHub Actions, where the plants run. The test never sets the variable, which
// would approve plugins on a person's machine.
func heldLeftOut(t *testing.T) bool {
	t.Helper()
	if slices.Contains(configtest.Inherited(), "GITHUB_ACTIONS=true") {
		return false
	}
	out, ok := presetRun(t, pluginPresetCopy(t))
	if !ok || !strings.Contains(out, "left out, since it approves plugins and runs on GitHub Actions alone") {
		t.Errorf("off GitHub: ok %v, output %q, want a pass saying the step is left out", ok, out)
	}
	return true
}

func TestTheGeneratedPresetsMemberHoldsThePinnedPluginsAndIsRedOnEachPlant(t *testing.T) {
	t.Parallel() // each case runs over a copy of its own, approved in a state folder of its run alone
	// While the tree holds plugins/lock.yaml and no plugins/lock.json, the
	// member skips, with exit 0 (gragas-dev preset-plugins, lockWaitsForContract3),
	// so no plant can be red. A test may not t.Skip without an allow-list
	// entry, so over that tree the test holds the wait itself: a clean copy
	// is green and says it waits. The change that brings the bundles to
	// contract 3 deletes this branch with the member's.
	m := builtMember(t)
	if _, err := os.Stat(filepath.Join(root, "plugins", "lock.json")); err != nil {
		if _, err := os.Stat(filepath.Join(root, "plugins", "lock.yaml")); err == nil {
			out, ok := presetRun(t, pluginPresetCopy(t))
			if !ok || !strings.Contains(out, "the preset step waits for the contract 3 bundles and runs nothing") {
				t.Errorf("a tree with plugins/lock.yaml and no plugins/lock.json: ok %v, output %q, want a pass saying the step waits for the contract 3 bundles", ok, out)
			}
			return
		}
	}
	if heldLeftOut(t) {
		return
	}
	// The rulebook binds changie, goreleaser and gragas too, and no plugin of
	// theirs is released; the identity lists them in hand_written_presets, so
	// preset --check names each as hand-written and does not compare it, and
	// is not refused.
	// golangci-lint is approved by its pin and served: its one file is
	// compared, and golangci-lint@2.0.0 makes the committed one byte for byte
	// (birdtable/gragas-plugins#33), so the member passes and is a member of
	// generated-files.
	t.Run("a clean copy", func(t *testing.T) {
		t.Parallel()
		dir := pluginPresetCopy(t)
		out, ok := presetRun(t, dir)
		if !ok {
			t.Errorf("a clean copy: red, output %q, want a pass: the pinned plugin makes the committed preset", out)
		}
		for _, want := range []string{
			"changie: hand-written (hand_written_presets), so not compared",
			"goreleaser: hand-written (hand_written_presets), so not compared",
			"gragas: hand-written (hand_written_presets), so not compared",
			"3 preset files compared, none differs",
			"approved in a state folder of this run",
			"each plugin call held to a limit of " + memberCallLimit + " this run's build stamped",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("a clean copy: output %q, want %q: the hand-written tools named and the three preset files of the pinned release compared", out, want)
			}
		}
		if strings.Contains(out, "no plugin is installed") {
			t.Errorf("a clean copy: output %q, want no tool refused for want of a plugin", out)
		}
	})
	t.Run("a pin whose digest is not the lock's", func(t *testing.T) {
		t.Parallel()
		dir := pluginPresetCopy(t)
		out, ok := plantedPresetRun(t, m, dir, "tools.yaml", func(b []byte) []byte {
			s := string(b)
			i := strings.Index(s, `digest: "sha256:`)
			if i < 0 {
				t.Fatal("tools.yaml pins no plugin digest to plant over")
			}
			i += len(`digest: "sha256:`)
			c := byte('0')
			if s[i] == '0' {
				c = '1'
			}
			return []byte(s[:i] + string(c) + s[i+1:])
		})
		if ok || !strings.Contains(out, "and tools.yaml pins sha256:") {
			t.Errorf("a planted pin: ok %v, output %q, want a failure naming the lock's digest and the pin", ok, out)
		}
	})
	t.Run("one byte of the committed bundle", func(t *testing.T) {
		t.Parallel()
		dir := pluginPresetCopy(t)
		out, ok := plantedPresetRun(t, m, dir, "plugins/golangci-lint/2.0.0/testdata/golden/preset.golden", flipLast)
		if ok || !strings.Contains(out, "was not approved by its pin") {
			t.Errorf("a changed bundle: ok %v, output %q, want a failure saying the plugin was not approved by its pin", ok, out)
		}
	})
	t.Run("no lock", func(t *testing.T) {
		t.Parallel()
		dir := pluginPresetCopy(t)
		if err := os.Remove(filepath.Join(dir, "plugins", "lock.yaml")); err != nil {
			t.Fatal(err)
		}
		if out, ok := m.run(t, dir); ok || !strings.Contains(out, "the plugin lock could not be read") {
			t.Errorf("no lock: ok %v, output %q, want a failure saying the lock could not be read", ok, out)
		}
	})
	// The plugin's manifest does not extend (extends: false), so gragas writes
	// its preset once, and its manifest asks for the mark (mark: true): while
	// the file opens with the mark, preset --check holds it byte for byte, and
	// it is red where the file is not there. A project takes the file as its
	// own by removing the mark, and preset --check then reads it as the
	// project's; the member refuses that here, naming the file, so this
	// repository's preset is always what the plugin makes. The plants are the
	// file taken away, a line edited with the mark kept, and a line edited with the mark removed.
	// a bound tool with its file missing is red
	t.Run("a preset the plugin makes, taken away", func(t *testing.T) {
		t.Parallel()
		dir := pluginPresetCopy(t)
		if err := os.Remove(filepath.Join(dir, "presets", "golangci-lint", "golangci.yml")); err != nil {
			t.Fatal(err)
		}
		if out, ok := m.run(t, dir); ok || !strings.Contains(out, "the presets are not what the installed plugins make") {
			t.Errorf("no preset: ok %v, output %q, want a failure saying the presets are not what the plugins make", ok, out)
		}
	})
	const preset = "presets/golangci-lint/golangci.yml"
	// edited is the committed preset with its default linters turned off, the
	// edit a reviewer planted, and the mark removed when unmark is set.
	edited := func(t *testing.T, unmark bool) func([]byte) []byte {
		t.Helper()
		return func(b []byte) []byte {
			s := string(b)
			if !strings.Contains(s, "\n  default: standard") {
				t.Fatalf("%s holds no `default: standard` to plant over", preset)
			}
			s = strings.Replace(s, "\n  default: standard", "\n  default: none", 1)
			if unmark {
				first, rest, _ := strings.Cut(s, "\n")
				if !strings.Contains(first, link.Mark()) {
					t.Fatalf("%s's first line is %q, not the mark", preset, first)
				}
				s = rest
			}
			return []byte(s)
		}
	}
	t.Run("a line edited, the mark kept", func(t *testing.T) {
		t.Parallel()
		dir := pluginPresetCopy(t)
		if out, ok := plantedPresetRun(t, m, dir, preset, edited(t, false)); ok || !strings.Contains(out, "the presets are not what the installed plugins make") {
			t.Errorf("an edit under the mark: ok %v, output %q, want preset --check red on the file", ok, out)
		}
	})
	// a bound tool with its mark removed and a line edited is red (2429's row)
	t.Run("the mark removed and a line edited", func(t *testing.T) {
		t.Parallel()
		dir := pluginPresetCopy(t)
		out, ok := plantedPresetRun(t, m, dir, preset, edited(t, true))
		if ok || !strings.Contains(out, preset+" does not open with the mark, and golangci-lint@2.0.0's manifest asks for it") {
			t.Errorf("the mark removed: ok %v, output %q, want a failure naming the file and the mark its manifest asks for", ok, out)
		}
	})
}
