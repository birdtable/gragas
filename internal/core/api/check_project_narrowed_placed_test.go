package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPlacedFileWithOptionsOfARuleNotFollowedIsOutOfDateUntilPlacedAgain: the
// project has one of two parts, and its placed file and lock hold the options
// of both rules.
//
// Risk: such a file is called edited, or is still out of date after the line
// that mends it is run.
func TestAPlacedFileWithOptionsOfARuleNotFollowedIsOutOfDateUntilPlacedAgain(t *testing.T) {
	t.Parallel()
	const one, both = `depguard on {"rules":{"a":true}}` + "\n", `depguard on {"rules":{"a":true,"b":true}}` + "\n"
	const tool, confAt = "golangci-lint", ".gragas/presets/golangci-lint/standin.conf"
	doc := releasedBook(t)
	doc.Identity.Name, doc.Identity.Version = "example", "1.0.0"
	doc.Identity.Extends, doc.Exclusions = nil, nil
	at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
	second := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.2" })
	b := doc.Rules[at].Bindings[0]
	b.Tool, b.Key, b.Target, b.Rung, b.Value = tool, "depguard", "source", 0, true
	for i := range doc.Rules {
		doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
		if doc.Rules[i].Origin == model.Imported {
			doc.Rules[i].Origin = model.Authored
		}
	}
	b.Options = map[string]any{"rules": map[string]any{"a": true}}
	doc.Rules[at].Bindings = []model.Binding{b}
	b.Options = map[string]any{"rules": map[string]any{"b": true}}
	doc.Rules[second].Bindings, doc.Rules[second].Status = []model.Binding{b}, doc.Rules[at].Status
	doc.Rules[second].Scope = &model.RuleScope{Parts: []string{"web"}}

	var ports port.Ports
	var ask coreapi.ProjectAsk
	var root model.Root
	var w *porttest.World
	in := placedProject{
		tool:   tool,
		have:   presetKeys + both,
		bundle: func(string) string { return bookText(t, doc) },
		wrap:   func(p *port.Ports, a *coreapi.ProjectAsk) { ports, ask = *p, *a },
		install: func(world *porttest.World, at model.Root) *porttest.StandinPlugin {
			w, root = world, at
			w.SeedRepo(at, porttest.Repo{Index: map[string]string{confAt: presetKeys + both}})
			w.SeedSchemas("v3/history.schema.json")
			p := reads(world, at)
			p.Facts.Name, p.Facts.Tool, p.Facts.Programs[0].Found.ID = tool, tool, tool
			p.Facts.MembersAdd = []plugin.MembersAdd{{Key: "depguard", Options: []string{"rules"}}}
			world.PluginsOf().Install(string(at), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
			p.OnBuild = func(req plugin.BuildRequest) (plugin.BuildResponse, error) {
				text := releaseAndOwn(req)
				for _, pkg := range req.Packages {
					for _, e := range pkg.Entries {
						if e.Key == "depguard" && e.Options != nil {
							options, err := canon.Encode(e.Options, canon.Canonical)
							if err != nil {
								return plugin.BuildResponse{}, err
							}
							text += "depguard on " + strings.TrimSpace(string(options)) + "\n"
						}
					}
				}
				return builtConf(text), nil
			}
			return p
		},
	}
	got, _, err := in.check(t)
	if err != nil {
		t.Fatal(err)
	}
	said := placedSaid(got)
	if strings.Contains(said, "\n") || !strings.HasPrefix(said, "placed-file-out-of-date "+confAt+": ") ||
		!strings.Contains(said, "is out of date: ") || !strings.HasSuffix(said, " | type gragas preset to place it again") {
		t.Fatalf("check says of the placed files:\n%s\nwant the one out of date line, with the line that mends it", said)
	}

	change, refused, err := coreapi.PresetProject(t.Context(), ports, changeAsk(root, "gragas preset"), string(root), ".gragas/pin.json", ask)
	if err != nil || refused != nil {
		t.Fatal(refused, err)
	}
	if out := change.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("gragas preset ended %q (%v)", out.Word, out.Cause)
	}
	placed, err := w.Ports().Tree.Read(root, confAt)
	if err != nil || string(placed) != presetKeys+one {
		t.Errorf("the placed file is %q, %v; want the followed rule's options alone", placed, err)
	}
	again, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), ".gragas/pin.json", ask)
	if err != nil {
		t.Fatal(err)
	}
	if said := placedSaid(again); said != "" {
		t.Errorf("after gragas preset, check says of the placed files:\n%s", said)
	}
}
