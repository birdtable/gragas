package coreapi_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// astRule is a value file shaped as ast-grep's rule: a mapping that nests a
// list of mappings, a mapping in one of them, and a list of lists.
const astRule = `rule:
  any:
    - pattern: console.log($A)
    - kind: call_expression
      has: {field: function, regex: log}
  not:
    inside:
      kind: catch_clause
groups: [[a, b], [c]]
limit: 3
`

// astValue is astRule as the loader reads it back.
func astValue() any {
	return map[string]any{
		"rule": map[string]any{
			"any": []any{
				map[string]any{"pattern": "console.log($A)"},
				map[string]any{"kind": "call_expression", "has": map[string]any{"field": "function", "regex": "log"}},
			},
			"not": map[string]any{"inside": map[string]any{"kind": "catch_clause"}},
		},
		"groups": []any{[]any{"a", "b"}, []any{"c"}},
		"limit":  int64(3),
	}
}

// valueWorld is the preset book with lint-a served by the stand-in plugin and
// more files at the root; seen is the value the plugin was last handed.
func valueWorld(t *testing.T, more map[string]string) (*porttest.World, model.Root, *porttest.StandinPlugin) {
	t.Helper()
	w, root := presetBook(t, presetRulesActive(), more)
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Extends = true
	p.Facts.Preset = &plugin.ManifestPreset{Path: "standin.conf", Mark: true}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	return w, root, p
}

func valueBind(file string) model.BindRule {
	return model.BindRule{ID: "go.errors.2", ValueFile: file,
		Binding: model.Binding{Tool: "lint-a", Target: "source", Key: "ast", Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}}
}

// TestAValueFileRoundTripsThroughTheRulesFile: a bind with a value file shaped
// as ast-grep's rule hands the plugin the mapping, writes it into the rules
// file in block form, the loader reads back the same value, and the same bind
// again has nothing to do. Risk: a list of mappings written so that it reads
// back as another value, or a second bind that adds the binding twice.
func TestAValueFileRoundTripsThroughTheRulesFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root, p := valueWorld(t, map[string]string{"values/ast.yaml": astRule})
	handed := false
	p.OnPreset = func(r plugin.PresetRequest) (plugin.PresetResponse, error) {
		for _, e := range r.Entries {
			handed = handed || e.Key == "ast" && e.Value != nil
		}
		return plugin.PresetResponse{Files: []plugin.PresetFile{{Path: "standin.conf", Text: "x\n"}}}, nil
	}
	c, ref, err := coreapi.Bind(ctx, w.Ports(), coreapi.OverlayAsk{ChangeAsk: changeAsk(root, "gragas bind go.errors.2")}, valueBind("values/ast.yaml"))
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(ctx, ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	if !handed {
		t.Error("the plugin's preset was not handed the value")
	}
	text := read(t, w, root, "book/language/go/rules/errors.yaml")
	if !strings.Contains(text, "            any:\n              - pattern: console.log($A)\n              - has:\n") {
		t.Errorf("the list of mappings is not written in block form:\n%s", text)
	}
	l, err := format.Load(ctx, w.Ports().Tree, w.Ports().Schema, root)
	if err != nil {
		t.Fatal(err)
	}
	var got any
	for _, r := range l.Book.Rules {
		for _, b := range r.Bindings {
			if r.ID == "go.errors.2" && b.Key == "ast" {
				got = b.Value
			}
		}
	}
	if !reflect.DeepEqual(got, astValue()) {
		t.Errorf("the value read back = %#v\nwant %#v", got, astValue())
	}
	again, ref, err := coreapi.Bind(ctx, w.Ports(), coreapi.OverlayAsk{ChangeAsk: runTwo(changeAsk(root, "gragas bind go.errors.2"))}, valueBind("values/ast.yaml"))
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := again.Apply(ctx, ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("the same bind again ended %q nothing=%v; want nothing to do", out.Word, out.Nothing)
	}
}

// TestAValueFileItCannotTakeIsRefused: a file that is not there, outside the
// repository, over the bound, of two documents, of no value, of an empty
// mapping, or holding a date, and a value given with --value as well, are each
// refused with a hint before anything is written. Risk: a value the record
// cannot carry, or one read from outside the repository.
func TestAValueFileItCannotTakeIsRefused(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"v/two.yaml": "a: 1\n---\nb: 2\n", "v/null.yaml": "~\n", "v/empty.yaml": "{}\n",
		"v/date.yaml": "since: 2026-01-01\n", "v/big.yaml": "a: " + strings.Repeat("x", coreapi.MostValueFile) + "\n",
		"v/ok.yaml": "a: 1\n",
	}
	for name, req := range map[string]model.BindRule{
		"not there": valueBind("v/none.yaml"),
		"outside":   valueBind("../v.yaml"),
		"over":      valueBind("v/big.yaml"),
		"two":       valueBind("v/two.yaml"),
		"null":      valueBind("v/null.yaml"),
		"empty":     valueBind("v/empty.yaml"),
		"date":      valueBind("v/date.yaml"),
		"both":      func() model.BindRule { r := valueBind("v/ok.yaml"); r.Binding.Value = true; return r }(),
	} {
		w, root, _ := valueWorld(t, files)
		_, ref, err := coreapi.Bind(context.Background(), w.Ports(), coreapi.OverlayAsk{ChangeAsk: changeAsk(root, "gragas bind go.errors.2")}, req)
		if err != nil || ref == nil || ref.Hint() == "" {
			t.Errorf("%s: ref = %v, err = %v; want a refusal with a hint", name, ref, err)
		}
	}
}

// TestAValueThePluginRefusesIsNotWritten: the plugin's preset is judged on
// the value the file holds when the plan is made, and its failure ends the
// bind with the rules file as it was. Planted failure: a stand-in that
// refuses a mapping, which a plan made without the value would never meet.
func TestAValueThePluginRefusesIsNotWritten(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root, p := valueWorld(t, map[string]string{"values/ast.yaml": astRule})
	p.OnPreset = func(r plugin.PresetRequest) (plugin.PresetResponse, error) {
		for _, e := range r.Entries {
			if e.Key == "ast" {
				return plugin.PresetResponse{}, errors.New("lint-a takes no mapping at ast")
			}
		}
		return plugin.PresetResponse{Files: []plugin.PresetFile{{Path: "standin.conf", Text: "x\n"}}}, nil
	}
	before := read(t, w, root, "book/language/go/rules/errors.yaml")
	c, ref, err := coreapi.Bind(ctx, w.Ports(), coreapi.OverlayAsk{ChangeAsk: changeAsk(root, "gragas bind go.errors.2")}, valueBind("values/ast.yaml"))
	if err == nil && ref == nil {
		if out := c.Apply(ctx, ""); out.Word == model.Done {
			t.Fatal("a value the plugin refuses was bound")
		}
	}
	if after := read(t, w, root, "book/language/go/rules/errors.yaml"); after != before {
		t.Errorf("the rules file changed:\n%s", after)
	}
}
