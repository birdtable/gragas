package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// hooksFolder is a history whose index holds entries and whose git takes hooks
// from the folder here.
type hooksFolder struct {
	listedIndex
	here model.HooksHere
	err  error
}

func (h hooksFolder) HooksHere(context.Context, model.Root, []string) (model.HooksHere, error) {
	return h.here, h.err
}

// Planted failures: a clone where git starts none of the project's hooks is
// told nothing; the line that would mend it ends the run by itself; a folder of
// this machine is shown.
func TestCheckSaysWhichHookGitDoesNotStart(t *testing.T) {
	t.Parallel()
	const id = "gates.hooks.2"
	files := maps.Clone(cleanTiers(t))
	files["lefthook.yml"] = "pre-commit:\n  commands: {}\n"
	index := listedIndex{entries: []model.Entry{{Path: "go.mod"}, {Path: "lefthook.yml"}}}
	row := func(got model.ProjectCheck) []string {
		var out []string
		for _, n := range got.NotChecked {
			if strings.HasPrefix(n.Msg, "whether git starts") {
				out = append(out, n.Msg)
			}
		}
		return out
	}
	const account, alone = "the clone's and the account's git settings", "the clone's git settings alone, since there is no home folder"
	gates := []string{"gates", "go", "supply"}
	for name, c := range map[string]struct {
		history hooksFolder
		parts   []string
		found   []string
		rows    int
		ci      bool
		by      string
	}{
		"nothing there":        {hooksFolder{listedIndex: index}, gates, []string{"lefthook install"}, 0, false, account},
		"no home folder":       {hooksFolder{listedIndex: index, here: model.HooksHere{NoAccount: true}}, gates, []string{"lefthook install"}, 0, false, alone},
		"on CI":                {hooksFolder{listedIndex: index}, gates, nil, 0, true, ""},
		"armed":                {hooksFolder{listedIndex: index, here: model.HooksHere{Files: map[string]model.HookThere{"pre-commit": {}}}}, gates, nil, 0, false, ""},
		"the part not pinned":  {hooksFolder{listedIndex: index}, []string{"go", "supply"}, nil, 0, false, ""},
		"git would not answer": {hooksFolder{listedIndex: index, err: errors.New("fatal: someone keeps it elsewhere")}, gates, nil, 1, false, ""},
	} {
		got := heldUnderAsk(t, c.parts, files, nil, func(a *coreapi.ProjectAsk) {
			a.CI = c.ci
			a.OpenHistory = func() (port.History, error) { return c.history, nil }
		})
		var found []string
		for _, f := range ofKind(got, model.GateHooksNotRun) {
			found = append(found, f.Fix)
			if f.Rule != id || f.File != "lefthook.yml" || f.Fails() {
				t.Errorf("%s: finding %+v, want %s of lefthook.yml, only listed", name, f, id)
			}
			want := id + ": git does not start pre-commit in this clone, by " + c.by + ": it takes hooks from another folder, which holds no file of that name"
			if f.Msg != want {
				t.Errorf("%s: %q, want %q", name, f.Msg, want)
			}
		}
		if !slices.Equal(found, c.found) {
			t.Errorf("%s: mends %q, want %q", name, found, c.found)
		}
		rows := row(got)
		if len(rows) != c.rows || strings.Contains(strings.Join(rows, " "), "elsewhere") {
			t.Errorf("%s: rows %q, want %d and none of git's words", name, rows, c.rows)
		}
	}
}
