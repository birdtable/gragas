package coreapi

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAPlaceNobodyFilledWritesNoPreset: a binding that leaves a place for the
// project, and a null in the options or in the value, reach no plugin's request.
// Risk: a plugin writes a linter file with a null where a name belongs, and the
// linter holds nothing there.
func TestAPlaceNobodyFilledWritesNoPreset(t *testing.T) {
	t.Parallel()
	binding := func(options map[string]any, fills any) model.Binding {
		return model.Binding{Tool: "standin", Target: "source", Key: "k", Severity: "error", Options: options, Fills: fills}
	}
	plain := binding(map[string]any{"deny": []any{"fmt"}}, nil)
	placed := binding(map[string]any{"files": nil, "deny": []any{nil, "fmt"}}, map[string]any{"/files": "views", "/deny/0": "layers.core"})
	bare := binding(map[string]any{"deny": []any{nil, "fmt"}}, nil)
	valued := bare
	valued.Options, valued.Value = nil, []any{nil, "fmt"}
	for name, c := range map[string]struct {
		entry link.Entry
		want  string // what the refusal holds, "" for a request
	}{
		"no place":                    {entry: link.Entry{Binding: plain}},
		"a place":                     {entry: link.Entry{Binding: placed}, want: "standin: k has the place layers.core at /deny/0, which nobody filled"},
		"a place of a binding behind": {entry: link.Entry{Binding: plain, Bound: []link.Bound{{Rule: "go.a.1", Binding: placed}}}, want: "which nobody filled"},
		"a null with no place for it": {entry: link.Entry{Binding: bare}, want: "standin: k has a null in its options"},
		"a null in the value":         {entry: link.Entry{Binding: valued}, want: "standin: k has a null in its value"},
		"a null deep in the options":  {entry: link.Entry{Binding: binding(map[string]any{"a": []any{map[string]any{"b": nil}}}, nil)}, want: "has a null in its options"},
	} {
		m := plugin.Tool{ToolVersions: ">=1.0.0 <2.0.0", Build: &plugin.ManifestBuild{}}
		c.entry.Rules = []model.RuleID{"go.a.1"}
		req, _, err := releaseBuild(model.Book{}, "standin", m, nil, []link.Entry{c.entry})
		switch {
		case c.want == "" && (err != nil || len(req.Packages[0].Entries) != 1):
			t.Errorf("%s: the request is %+v, %v; want one entry", name, req, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || !reflect.DeepEqual(req, plugin.BuildRequest{})):
			t.Errorf("%s: the request is %+v, %v; want none, and %q", name, req, err, c.want)
		}
	}
}

// TestCheckFillsRefusesWhatNoProjectCouldFill: each binding is filled once with
// the places' examples. Risk: a release ships a spot or a group that is not
// there, and the first project to name the place finds it.
func TestCheckFillsRefusesWhatNoProjectCouldFill(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		fills, refused string
	}{
		"a group of the example":   {fills: "layers.core"},
		"a group it has not":       {fills: "layers.shell", refused: "a group the place's example has not"},
		"a place the book has not": {fills: "gone", refused: "has not"},
		"a place with no example":  {fills: "views"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{
				{ID: "layers", Shape: "sets", Example: `{"core":["core/**"]}`},
				{ID: "views", Shape: "paths"},
			}}, Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Bindings: []model.Binding{
				{Key: "k", Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": c.fills}},
			}}}}
			err := checkFills(book)
			if c.refused == "" && err != nil || c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)) {
				t.Errorf("err %v, want %q", err, c.refused)
			}
		})
	}
}

// TestABindingThatWaitsSaysWhatShowsIt: validate asks for shown_by on a binding
// of an active must rule that waits for a place, and on no other. Risk: a new
// binding forgets its mark, and the rule then says nothing of which projects
// have what it is about.
func TestABindingThatWaitsSaysWhatShowsIt(t *testing.T) {
	t.Parallel()
	marks := []model.ShownMark{{Path: "**/*.tsx"}}
	for name, c := range map[string]struct {
		status   model.Status
		strength model.Strength
		fills    any
		options  map[string]any
		marks    []model.ShownMark
		want     int
	}{
		"waits with no mark": {status: model.Active, strength: model.Must, fills: map[string]any{"/deny/0": "views"}, want: 1},
		"waits with a mark":  {status: model.Active, strength: model.Must, fills: map[string]any{"/deny/0": "views"}, marks: marks},
		"a should":           {status: model.Active, strength: model.Should, fills: map[string]any{"/deny/0": "views"}},
		"a trial rule":       {status: model.Trial, strength: model.Must, fills: map[string]any{"/deny/0": "views"}},
		"no place":           {status: model.Active, strength: model.Must},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}}},
				Rules: []model.Rule{{ID: "go.a.1", Status: c.status, Strength: c.strength, Bindings: []model.Binding{
					{Tool: "lint", Key: "k", Options: map[string]any{"deny": []any{nil}}, Fills: c.fills, ShownBy: c.marks},
				}}}}
			got := unmarked(book)
			if len(got) != c.want || c.want > 0 && (got[0].Entity != "go.a.1" || !strings.Contains(got[0].Msg, "views")) {
				t.Errorf("unmarked = %+v; want %d", got, c.want)
			}
		})
	}
}

// TestAPathMarkOutsideTheGrammarIsAFinding: validate names a shown_by path that
// no file is seen by, of any rule. Risk: the rule has its mark, and waits in
// silence.
func TestAPathMarkOutsideTheGrammarIsAFinding(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Status: model.Trial, Strength: model.Should, Bindings: []model.Binding{
		{Tool: "lint", Key: "k", ShownBy: []model.ShownMark{{Path: "**/*.{ts,tsx}"}, {Path: "**/*.ts"}, {Dependency: "swr"}}},
	}}}}
	got := unmarked(book)
	if len(got) != 1 || got[0].Entity != "go.a.1" || !strings.Contains(got[0].Msg, "{ts,tsx}") {
		t.Errorf("unmarked = %+v; want the one pattern", got)
	}
}
