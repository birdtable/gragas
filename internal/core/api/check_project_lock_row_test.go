package coreapi_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const byHandText = "by hand\n"

// TestCheckIsRedOverALockRowNoReleasePlaces: a lock row written by hand, with
// the right digest, for a file below .gragas/presets/ that the release does not
// place never leaves check green.
//
// Risk: a file of rules nobody released is held by the lock and passes.
func TestCheckIsRedOverALockRowNoReleasePlaces(t *testing.T) {
	t.Parallel()
	// standin holds a must rule, so that its row counts
	bound := boundStandin(t)
	// the project whose own lines hold the must rule, as weakerChecked has it,
	// so that without a row by hand it ends done
	heldOwn := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := readsPlaced(w, root)
		w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
		return p
	}
	// other is a tool of the release for a part this project has none of
	other := func(in *placedProject) {
		in.install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
				read, ok := bookIn(data)
				read.ToolParts = map[string][]string{"other": {"py"}}
				return read, ok
			})
			return heldOwn(w, root)
		}
		in.shipped = func(tree map[string]string) {
			shipsPlugin(t, tree, "other", places, mergesOwn()...)
			tree["presets/other/standin.conf"] = "other lines\n"
		}
	}
	noAnswer := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := heldOwn(w, root)
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{}, errors.New("no answer")
		}
		return p
	}
	for name, c := range map[string]struct {
		row  string
		set  func(*placedProject)
		word model.Word
		kind model.GateKind // "" where no finding names the file
	}{
		// the control: without a row by hand the project ends done
		"no row by hand":                         {word: model.Done},
		"a name its tool's build does not place": {row: ".gragas/presets/standin/zz.conf", word: model.Findings, kind: model.GateInstalledFileDiffers},
		"a tool no part of the project uses":     {row: ".gragas/presets/other/zz.conf", set: other, word: model.Findings, kind: model.GatePlacedOutOfDate},
		"a tool the release does not know":       {row: ".gragas/presets/nobody/zz.conf", word: model.Findings, kind: model.GateInstalledFileDiffers},
		"a tool whose build gave no answer":      {row: ".gragas/presets/standin/zz.conf", set: func(in *placedProject) { in.install = noAnswer }, word: model.NotReady},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := placedProject{byHand: c.row, own: weakerText + "\n", bundle: bound, install: heldOwn, manifest: ownConfig(),
				wrap: readsScratch, files: map[string]string{weakerFile: standinRow}}
			if c.set != nil {
				c.set(&in)
			}
			got, _, err := in.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var of []model.GateKind
			for _, f := range got.Findings {
				if c.row != "" && f.File == c.row {
					of = append(of, f.Kind)
				}
			}
			var want []model.GateKind
			if c.kind != "" {
				want = []model.GateKind{c.kind}
			}
			if got.Word() != c.word || !slices.Equal(of, want) {
				t.Errorf("ends %q with %v of the file, want %q with %v; findings %+v, rows %+v", got.Word(), of, c.word, want, got.Findings, got.NotChecked)
			}
			if c.word == model.NotReady && !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Tool == "standin" }) {
				t.Errorf("no row of the tool: %+v", got.NotChecked)
			}
		})
	}
}
