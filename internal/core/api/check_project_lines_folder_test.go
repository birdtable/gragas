package coreapi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// lineless is a stand-in whose build asks for no line, as a tool run with its
// config named does.
type lineless struct{ answered }

func (l lineless) Build(ctx context.Context, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	got, err := l.answered.Build(ctx, req)
	got.Lines = nil
	return got, err
}

// TestAToolThatAsksForALineIsNotServedInAFolder. Risk: init prints a line that
// loads nothing for a project in a folder, and check ends ready over it.
func TestAToolThatAsksForALineIsNotServedInAFolder(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", nil)
	for _, c := range []struct {
		folder  string
		refused bool
	}{{"svc", true}, {"", false}} {
		o := ownSettings{tree: w.Ports().Tree, root: root, folder: c.folder, plugins: noPlugins{}, say: asIs}
		var to toPlace
		err := o.buildTool(t.Context(), answered{}, projectBooked{book: model.Book{}}, &to)
		var not *apply.NotReadyError
		if errors.As(err, &not) != c.refused || !c.refused && err != nil || c.refused && len(to.notes) != 0 {
			t.Errorf("a line, folder %q: %v, notes %q", c.folder, err, to.notes)
		}
		to = toPlace{}
		if err := o.buildTool(t.Context(), lineless{}, projectBooked{book: model.Book{}}, &to); err != nil || len(to.files) != 1 {
			t.Errorf("no line, folder %q: %v", c.folder, err)
		}
	}
	// a project in a folder that has it already: a finding for the tool that
	// asks for a line, and one row for the tool that asks for none
	held := w.Seed("/held", map[string]string{"svc/.gragas/presets/standin/built.json": "{}\n"})
	for _, k := range []struct {
		pl       port.Plugin
		findings int
		unshown  bool
	}{{openedBuild{}, 1, false}, {openedLineless{}, 0, true}} {
		c := placedCheck{tree: w.Ports().Tree, l: project.Loaded{Root: held, Folder: "svc", Records: project.Records{Lock: &model.LockRecord{}}}, from: toPlace{builds: []string{"standin"}},
			bare: map[string]bareBuild{}, built: map[string][]project.PlaceFile{}, lines: map[string][]plugin.AddLine{},
			ruled: map[string]map[string][]string{}}
		c.rulesOf = func(string) (int, []model.RuleID) { return 0, nil }
		c.ask.Plugins.Plugins, c.ask.Plugins.Root = installed{pl: k.pl}, held
		if err := c.tool(t.Context(), "standin"); err != nil {
			t.Fatal(err)
		}
		unshown := slices.ContainsFunc(c.out.NotChecked, func(r model.NotChecked) bool { return strings.Contains(r.Msg, "nobody has shown") })
		if len(c.out.Findings) != k.findings || unshown != k.unshown {
			t.Errorf("findings %v, rows %v", c.out.Findings, c.out.NotChecked)
		}
	}
}

type openedLineless struct{ lineless }

func (openedLineless) Close() error { return nil }
