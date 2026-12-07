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
