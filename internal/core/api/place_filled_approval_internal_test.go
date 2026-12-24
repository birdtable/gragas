package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// noneOpened is a release's plugins of which none may be asked for: a call of it
// is a fault of the test it is in.
type noneOpened struct {
	port.Plugins
	t *testing.T
}

func (u noneOpened) List(context.Context, string) ([]model.PluginRef, error) {
	u.t.Error("the plugins were listed to be opened")
	return nil, nil
}

func (u noneOpened) Open(_ context.Context, _ string, ref model.PluginRef) (port.Plugin, error) {
	u.t.Errorf("the plugin %s was opened", ref.Name)
	return nil, context.Canceled
}

// TestNoPluginFillsAPlaceBeforeTheReleaseIsApproved: with a plugin of the
// release not approved the pin's places open none, to rank two bindings or to
// merge one. The file they go into is left out and named, and the plan can't be
// applied; a file no named place goes into stays, with no word of it.
//
// Risk: a plugin nobody approved runs for a plan, since the project's pin names
// a place. Planted: the approval looked at after the bindings are ranked.
func TestNoPluginFillsAPlaceBeforeTheReleaseIsApproved(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, status model.Status, tool, value, place string) model.Rule {
		return model.Rule{ID: id, Status: status, Bindings: []model.Binding{{Tool: tool, Key: "k", Severity: model.SeverityError, Value: value,
			Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": place}}}}
	}
	files := []project.PlaceFile{{Tool: "standin", Name: "standin.json"}, {Tool: "standin", Name: "beside.json"}, {Tool: "other", Name: "other.json"}}
	merges := map[string]plugin.Merge{"standin": {Project: "project.json", File: "standin.json"}, "other": {Project: "project.json", File: "other.json"}}
	for name, c := range map[string]struct {
		rules []model.Rule
		left  bool
	}{
		"two bindings only a rank tells apart": {[]model.Rule{rule("go.a.1", model.Active, "standin", "low", "views"), rule("go.b.1", model.Active, "standin", "high", "views")}, true},
		"a rule on trial":                      {[]model.Rule{rule("go.a.1", model.Trial, "standin", "low", "views")}, true},
		"a rule not in the release's preset":   {[]model.Rule{rule("go.a.1", model.Proposed, "standin", "low", "views")}, false},
		"a place the pin does not name":        {[]model.Rule{rule("go.a.1", model.Active, "standin", "low", "pages")}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}, {ID: "pages", Shape: "paths"}}}, Rules: c.rules}
			brings := &pluginsYes{say: asIs, open: []model.PluginRef{{Name: "standin", Version: "1.0.0"}}}
			o := ownSettings{folder: "app", plugins: noneOpened{t: t}, say: asIs, release: brings}
			got, err := o.fill(t.Context(), toPlace{files: slices.Clone(files), merges: merges}, book, map[string]any{"views": []any{"web/**"}})
			if err != nil {
				t.Fatal(err)
			}
			want := files
			if c.left {
				want = files[1:]
			}
			if !slices.EqualFunc(got.files, want, func(a, b project.PlaceFile) bool { return a.Path() == b.Path() }) {
				t.Errorf("the plan places %+v, want %+v", got.files, want)
			}
			why, _ := brings.unanswered()
			said := strings.Join(brings.lines(asIs), "\n")
			if named := strings.Contains(why, "the places the pin names for standin"); named != c.left {
				t.Errorf("the plan is unanswered for %q, want the places named: %v", why, c.left)
			}
			if named := strings.Contains(said, "app/.gragas/presets/standin/standin.json is not shown: "); named != c.left {
				t.Errorf("the plan says:\n%s\nwant the file named: %v", said, c.left)
			}
			if strings.Contains(said+why, "other.json") {
				t.Errorf("the plan names a file no place goes into:\n%s\n%s", said, why)
			}
		})
	}
}
