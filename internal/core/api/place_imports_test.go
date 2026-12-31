package coreapi_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestPresetReadsTheModuleOfAPlaceFilledAsImports: the file check, preset
// and init have built is given the project's own module.
//
// Risk: a command hands no reader on, and no project can build the release's
// files.
func TestPresetReadsTheModuleOfAPlaceFilledAsImports(t *testing.T) {
	t.Parallel()
	const views = `"places":{"views":["a/**"]},`
	var ports port.Ports
	var ask coreapi.ProjectAsk
	var root model.Root
	var world *porttest.World
	var standin *porttest.StandinPlugin
	var built, compared []string
	var tree map[string]string
	in := placedProject{
		shipped: func(files map[string]string) { tree = files },
		tags:    `,"kind:cli","kind:service"`, members: views,
		own: "d on\n", have: "another\n",
		bundle: func(book string) string {
			was := `"key": "a", "target": "source",`
			return strings.Replace(oneStandinRule(t)(book), was, was+` "options": {"deny": [null]}, "fills": {"/deny/0": "views|imports"},`, 1)
		},
		wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
			a.Plugins.Dependencies = p.Dependencies
			ports, ask = *p, *a
		},
		install: func(w *porttest.World, at model.Root) *porttest.StandinPlugin {
			root, world = at, w
			w.SeedModule(at, "go.mod", "example.com/mine")
			w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
				book, ok := bookIn(data)
				book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
				return book, ok
			})
			p := reads(w, at)
			standin = p
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
			}
			p.OnBuild = func(req plugin.BuildRequest) (plugin.BuildResponse, error) {
				for _, pkg := range req.Packages {
					for _, e := range pkg.Entries {
						built = append(built, fmt.Sprint(e.Options))
					}
				}
				return builtConf(releaseAndOwn(req)), nil
			}
			p.OnCompare = func(req plugin.CompareRequest) (plugin.CompareResponse, error) {
				for _, pkg := range req.Packages {
					for _, e := range pkg.Entries {
						compared = append(compared, fmt.Sprint(e.Options))
					}
				}
				return plugin.CompareResponse{}, nil
			}
			return p
		},
	}
	if _, _, err := in.check(t); err != nil {
		t.Fatal(err)
	}
	said := func(by string) {
		t.Helper()
		if !strings.Contains(strings.Join(built, "\n"), "example.com/mine/a$") {
			t.Errorf("%s has the file built with %q", by, built)
		}
		built = nil
	}
	compares := func(by string) {
		t.Helper()
		if len(compared) == 0 || slices.ContainsFunc(compared, func(o string) bool { return !strings.Contains(o, "example.com/mine/a$") }) {
			t.Errorf("%s compares with %q", by, compared)
		}
		compared = nil
	}
	said("check")
	compares("check")
	change, refused, err := coreapi.PresetProject(t.Context(), ports, changeAsk(root, "gragas preset"), string(root), ".gragas/pin.json", ask)
	if err != nil || refused != nil {
		t.Fatal(refused, err)
	}
	change.Preview(t.Context())
	said("preset")
	compares("preset")

	fresh := world.Seed("fresh", map[string]string{".git": "gitdir: elsewhere\n"})
	world.SeedModule(fresh, "go.mod", "example.com/mine")
	world.PluginsOf().Install(string(fresh), model.PluginRef{Name: "standin", Version: "1.0.0"}, standin)
	lock, err := ports.Tree.Read(root, ".gragas/lock.json")
	if err != nil {
		t.Fatal(err)
	}
	var locked struct {
		Rulebooks []struct{ Fingerprint string }
	}
	if err := json.Unmarshal(lock, &locked); err != nil || len(locked.Rulebooks) != 1 {
		t.Fatal(err)
	}
	world.CommitTip(bookFrom, "withdrawn.json", jsonLine(noneOut))
	world.SeedSchemas("v3/history.schema.json")
	approvesShipped(world, tree)
	ch, err := coreapi.InitProject(ports, fresh, coreapi.ProjectInit{Rulebook: "example", Source: bookFrom, Version: "1.0.0", ContentHash: locked.Rulebooks[0].Fingerprint,
		Parts: []string{"go"}, Kinds: []string{"cli"}, Places: map[string]any{"views": []any{"a/**"}}, Releases: ask.Releases},
		coreapi.Lines{Command: "c", Applies: "c --apply", Who: "w"}, "run-9", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	if out, ok := ch.Preview(t.Context()); !ok {
		t.Fatalf("no plan: %+v, %v", out.Refusal, out.Cause)
	}
	said("init")
}
