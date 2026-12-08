package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/birdtable/gragas/internal/slots"
)

const lintBase = `linters:
  enable:
    - a
    # generated:linters:end
rules:
  # slot flags begin
  files: ["$all"]
  # slot flags end
`

// lintProject is a project holding files, pinned to release 1.0.0.
func lintProject(t *testing.T, files map[string]string) (*porttest.World, project.Loaded) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", files)
	return w, project.Loaded{Root: root, Pin: model.Pin{Rulebook: "example", Version: "1.0.0", Format: 1}}
}

// joinedLint is the file the base and the overrides make.
func joinedLint(t *testing.T, over string) string {
	t.Helper()
	j, err := slots.Join([]byte(lintBase), []byte(over), slots.Options{Mark: slots.Mark, BaseName: "base", ProjectName: "over"})
	if err != nil {
		t.Fatal(err)
	}
	return string(j.Text)
}

// TestTheProjectsLintFileIsComparedWithWhatTheReleaseAndTheOverridesMake: a
// file that is what they make is the same, a file that is not there is new,
// and a file that differs says its first line and whether that line lies in a
// slot. Risk: a hand edit inside a slot reported as outside it, or a missing
// file passed as the same.
func TestTheProjectsLintFileIsComparedWithWhatTheReleaseAndTheOverridesMake(t *testing.T) {
	t.Parallel()
	over := "flags: |\n  files: [\"$all\", \"!**/x/**\"]\n"
	want := joinedLint(t, over)
	for _, tc := range []struct {
		name     string
		have     *string
		state    coreapi.PresetState
		isNew    bool
		slot     string
		contains string
	}{
		{"the same", &want, coreapi.PresetSame, false, "", ""},
		{"not there", nil, coreapi.PresetDiffers, true, "", "it is not there"},
		{"differs in a slot", new(strings.Replace(want, "!**/x/**", "!**/y/**", 1)), coreapi.PresetDiffers, false, "flags", "lies in slot flags"},
		{"differs outside a slot", new(strings.Replace(want, "    - a\n", "    - z\n", 1)), coreapi.PresetDiffers, false, "", "outside every slot"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"lint/project.yml": over}
			if tc.have != nil {
				files[".golangci.yml"] = *tc.have
			}
			w, l := lintProject(t, files)
			got, err := coreapi.ProjectPresetOf(w.Ports(), l, []byte(lintBase), "dir/.golangci.yml", "lint-a")
			if err != nil {
				t.Fatal(err)
			}
			if got.State != tc.state || got.New != tc.isNew || got.Slot != tc.slot || !strings.Contains(got.First, tc.contains) {
				t.Errorf("got state %v new %v slot %q first %q, want state %v new %v slot %q first with %q", got.State, got.New, got.Slot, got.First, tc.state, tc.isNew, tc.slot, tc.contains)
			}
			if string(got.Data) != want {
				t.Errorf("the data is not what the release and the overrides make:\n%s", got.Data)
			}
		})
	}
}

// TestAProjectWithNoOverridesFileGetsTheReleasesPresetAsItIs: no
// lint/project.yml is a project that overrides nothing.
func TestAProjectWithNoOverridesFileGetsTheReleasesPresetAsItIs(t *testing.T) {
	t.Parallel()
	w, l := lintProject(t, map[string]string{".golangci.yml": joinedLint(t, "{}\n")})
	got, err := coreapi.ProjectPresetOf(w.Ports(), l, []byte(lintBase), "dir/.golangci.yml", "lint-a")
	if err != nil || got.State != coreapi.PresetSame {
		t.Fatalf("got %+v, %v, want the same", got, err)
	}
}

// TestOverridesThatDoNotFitThePresetAreNotReadyAndWriteNothing: text for a slot
// the preset lacks is a LintJoinError, which is ErrNotReady and names the file
// to mend. Risk: a misfit override written over the file anyway.
func TestOverridesThatDoNotFitThePresetAreNotReadyAndWriteNothing(t *testing.T) {
	t.Parallel()
	w, l := lintProject(t, map[string]string{"lint/project.yml": "nope: |\n  x\n", ".golangci.yml": "keep\n"})
	_, err := coreapi.ProjectPresetOf(w.Ports(), l, []byte(lintBase), "dir/.golangci.yml", "lint-a")
	var je *coreapi.LintJoinError
	if !errors.As(err, &je) || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "lint/project.yml") {
		t.Fatalf("got %v, want a LintJoinError that is not ready and names lint/project.yml", err)
	}
	if got, _ := w.File(l.Root, ".golangci.yml"); got != "keep\n" {
		t.Errorf("the file was changed:\n%s", got)
	}
}

// TestAPresetNamedForAnEngineFileOrNoFileIsNotReadyAndWritesNothing: a plugin
// whose preset path has the base name of the project's overrides, its pin, its
// lock, or any other file the engine keeps, or has no name at all, is refused
// as not ready with the file named, and nothing is read or written. Risk: a
// preset written over the project's own file, or over the folder.
func TestAPresetNamedForAnEngineFileOrNoFileIsNotReadyAndWritesNothing(t *testing.T) {
	t.Parallel()
	files := coreapi.ProjectNames{Lock: ".gragas/lock.yaml", Waivers: ".gragas/waivers.yaml", Baselines: ".gragas/baselines.yaml", State: ".gragas/state.yaml", Manifest: ".gragas/manifest.yaml"}
	for _, tc := range []struct{ name, at, say string }{
		{"the overrides", "dir/project.yml", "lint/project.yml"},
		{"the pin", "pin.yaml", ".gragas/pin.yaml"},
		{"the lock", "x/lock.yaml", ".gragas/lock.yaml"},
		{"the waivers", "waivers.yaml", ".gragas/waivers.yaml"},
		{"the baselines", "baselines.yaml", ".gragas/baselines.yaml"},
		{"the state", "state.yaml", ".gragas/state.yaml"},
		{"the manifest", "manifest.yaml", ".gragas/manifest.yaml"},
		{"the lint folder", "dir/lint", "own folder"},
		{"the engine folder", ".gragas", "own folder"},
		{"an empty path", "", "names no file"},
		{"the dot", ".", "names no file"},
		{"the parent", "..", "names no file"},
		{"the root", "/", "names no file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, l := lintProject(t, map[string]string{"keep.txt": "keep\n"})
			l.PinPath = ".gragas/pin.yaml"
			_, err := coreapi.ProjectPresetWith(w.Ports(), l, []byte(lintBase), tc.at, "lint-a", files)
			if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), tc.say) {
				t.Fatalf("got %v, want not ready naming %q", err, tc.say)
			}
			if got, _ := w.File(l.Root, "keep.txt"); got != "keep\n" {
				t.Errorf("the tree was changed:\n%s", got)
			}
		})
	}
}

// TestAPresetNamedForAFileTheEngineDoesNotKeepIsTaken: a name that is none of
// the engine's own is the project's lint file, so the refusal is not wider
// than the files it guards.
func TestAPresetNamedForAFileTheEngineDoesNotKeepIsTaken(t *testing.T) {
	t.Parallel()
	w, l := lintProject(t, nil)
	l.PinPath = ".gragas/pin.yaml"
	got, err := coreapi.ProjectPresetWith(w.Ports(), l, []byte(lintBase), "a/.golangci.yml", "lint-a", coreapi.ProjectNames{Lock: ".gragas/lock.yaml"})
	if err != nil || got.Path != ".golangci.yml" {
		t.Fatalf("got %q, %v, want .golangci.yml", got.Path, err)
	}
}

// TestMoreThanOneExtendingPresetIsRefusedAndNoneIsNoLintPreset: a release that
// makes two presets a project extends is not ready, naming the count, and one
// that makes none is NoLintPreset. Risk: the overrides applied to the first of
// two files.
func TestMoreThanOneExtendingPresetIsRefusedAndNoneIsNoLintPreset(t *testing.T) {
	t.Parallel()
	if _, err := coreapi.SoleLintOf("1.0.0", "a.yml", "b.yml"); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "makes 2 presets") {
		t.Errorf("two: got %v, want not ready naming 2 presets", err)
	}
	var none *coreapi.NoLintPreset
	if _, err := coreapi.SoleLintOf("1.0.0"); !errors.As(err, &none) || !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("none: got %v, want NoLintPreset", err)
	}
	if at, err := coreapi.SoleLintOf("1.0.0", "a.yml"); err != nil || at != "a.yml" {
		t.Errorf("one: got %q, %v, want a.yml", at, err)
	}
}
