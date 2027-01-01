package coreapi

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// onlyShows is a stand-in that answers no file to load where it is given no
// entry, as a plugin of a tool with nothing on does.
type onlyShows struct {
	answered
	asked *int
}

func (l onlyShows) Manifest() plugin.Tool {
	m := l.answered.Manifest()
	m.Targets = []plugin.Target{plugin.TargetSource}
	return m
}

func (l onlyShows) Build(_ context.Context, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	*l.asked++
	out := plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "shown.json", Text: "{}\n", Role: plugin.RoleShown}}}
	if len(req.Packages[0].Entries) > 0 {
		out.Files = append(out.Files, plugin.BuiltFile{Path: "built.json", Text: "{}\n", Role: plugin.RoleBuilt})
	}
	return out, nil
}

// TestAToolWithNoEntryLeftForAReleaseIsNotAsked: where every binding of a tool
// waits for a project's places, or rules apart state its key and no active rule
// holds either side, the release asks its plugin nothing and ships it no file.
//
// Risk: a plugin rightly answers no file to load, and the release is refused.
func TestAToolWithNoEntryLeftForAReleaseIsNotAsked(t *testing.T) {
	t.Parallel()
	rule := func(id string, status model.Status, value int, fills any) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: status, Strength: model.Must, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "max", Value: value, Severity: model.SeverityError, Rung: 1,
				Options: map[string]any{"ignore": []any{"a", nil}}, Fills: fills}}}
	}
	waits := map[string]any{"/ignore/1": "views"}
	plain := func(id string, value int) model.Rule {
		r := rule(id, model.Trial, value, nil)
		r.Bindings[0].Options = nil
		return r
	}
	for name, c := range map[string]struct {
		rules []model.Rule
		note  string
	}{
		"every binding waits":                  {[]model.Rule{rule("go.a.1", model.Active, 1, waits)}, "standin: go.a.1 waits for views"},
		"rules apart, and neither side stands": {rules: []model.Rule{plain("go.a.1", 1), plain("sql.b.1", 2)}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := model.Book{Rules: c.rules, Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths", Example: `["v/**"]`}}}}
			asked := 0
			files, notes, err := pluginPresetFiles(t.Context(), port.Ports{}, "/book", book, link.ChainOf(book, nil),
				map[string]port.Plugin{"standin": onlyShows{asked: &asked}})
			if err != nil || asked != 0 || len(files) != 0 {
				t.Fatalf("pluginPresetFiles = %+v, %v, the plugin asked %d times; want no file, no error and no question", files, err, asked)
			}
			var said []string
			for _, n := range notes {
				said = append(said, n(asIs))
			}
			if !strings.Contains(strings.Join(said, "\n"), c.note) {
				t.Errorf("the notes %q do not say %q", said, c.note)
			}
		})
	}
}
