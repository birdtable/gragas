package coreapi

import (
	"errors"
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// readNaming is one read of glob by a config at the project's root, over a
// project where git tracks tracked.json alone.
func readNaming(t *testing.T, glob string) error {
	t.Helper()
	files := map[string]string{
		"tracked.json": "{}", ".gragas/presets/tsc/tsconfig.json": "{}", "node_modules/base/tsconfig.json": "{}", "base": "a file", "base.json": "{}",
	}
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", files)
	w.Track(root, "tracked.json")
	w.SeedRepo(root, porttest.Repo{Index: map[string]string{"tracked.json": "{}"}})
	w.Seed("/scratch", nil)
	ports := w.Ports()
	var untracked error
	c := closing{StepRunner: silentRunner{}, tree: fileInTheWay{ports.Tree}, writer: ports.Writer, root: root, scratch: "/scratch",
		history: func() (port.History, error) { return ports.History, nil }, untracked: &untracked}
	if _, err := c.Run(t.Context(), 0, 0, plugin.Step{Read: &plugin.Read{Glob: glob}}); err != nil {
		t.Fatalf("%s: the read itself ends %v", glob, err)
	}
	return untracked
}

// fileInTheWay answers for a name below base as a system does where base is a
// plain file, which is another error than that nothing stands there.
type fileInTheWay struct{ port.Tree }

func (f fileInTheWay) Stat(root model.Root, name string) (model.Entry, error) {
	if name == "base/tsconfig.json" {
		return model.Entry{}, errors.New("not a directory")
	}
	return f.Tree.Stat(root, name)
}

// TestARefusalOverAnUntrackedFileSaysToAddIt: a config that extends a placed
// preset git does not track is told so in the words every tool's read has, and
// the file is named for the last line. A read that names a tracked file, a
// missing one, a package's or a set of files keeps the plugin's own words.
func TestARefusalOverAnUntrackedFileSaysToAddIt(t *testing.T) {
	t.Parallel()
	const preset = ".gragas/presets/tsc/tsconfig.json"
	refused := fmt.Errorf("%w: it is not a tracked file", plugins.ErrRefused)
	untracked := readNaming(t, "./"+preset)
	got := untrackedOver(t.Context(), refused, untracked)
	want := "the file " + preset + " is not given to a read of the config at the project's root: it is not tracked: add it to git, then check again: " + port.ErrRefused.Error()
	if got.Error() != want || untrackedIn(got) != preset {
		t.Errorf("said %q naming %q, want %q", got, untrackedIn(got), want)
	}
	// a file in no folder of its own, met by a config at the project's root
	if got := untrackedOver(t.Context(), refused, readNaming(t, "./base.json")); untrackedIn(got) != "base.json" {
		t.Errorf("an untracked base.json is said as %v", got)
	}
	other := errors.New("the tool ran out of time")
	if got := untrackedOver(t.Context(), other, untracked); !errors.Is(got, other) {
		t.Errorf("an end that is no refusal is said as %v", got)
	}
	// the look below a plain file fails, which keeps no words and ends no read
	for _, glob := range []string{"tracked.json", "gone.json", "base/tsconfig.json", "node_modules/base/tsconfig.json", ".gragas/presets/tsc/*.json"} {
		if got := untrackedOver(t.Context(), refused, readNaming(t, glob)); !errors.Is(got, refused) || untrackedIn(got) != "" {
			t.Errorf("%s: the refusal is said as %v", glob, got)
		}
	}
}
