package coreapi_test

import (
	"context"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// scopeKeeper is Steps that keeps each scope they are bound with.
type scopeKeeper struct {
	port.Steps
	mu    sync.Mutex
	bound []plugin.Scope
}

func (k *scopeKeeper) Bind(ctx context.Context, s plugin.Scope) (port.StepRunner, error) {
	k.mu.Lock()
	k.bound = append(k.bound, s)
	k.mu.Unlock()
	return k.Steps.Bind(ctx, s)
}

// TestAProjectInAFolderReadsItsOwnBuiltFile: a config of a project below the
// repository's root, its plugins asked at its folder as the command line asks, that takes in the file gragas built for its tool is read,
// with no config.project in the manifest. Risk: the project's own built file
// refused as another file, so check never ends 0 there.
// Planted: the read counted from the plugins' root (the folder's case red).
func TestAProjectInAFolderReadsItsOwnBuiltFile(t *testing.T) {
	t.Parallel()
	const built, config = ".gragas/presets/standin/standin.conf", "standin.yml"
	doc := twoStandinRules(t)
	for name, c := range map[string]struct {
		folder string
		shape  bool // the read is laid out in the project's shape
	}{"at the root": {}, "in a folder": {folder: "svc"}, "in a folder, in its shape": {folder: "svc", shape: true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			folder, asked, given, glob := c.folder, "", "", ""
			var top, askedAt model.Root
			scopes := &scopeKeeper{}
			got, _, err := (placedProject{
				held: presetKeys, folder: folder, files: map[string]string{config: "a on\n", "x.go": "package p\n"},
				manifest: []string{
					`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"]}, "wiring": {"run_line": "standin run"}, `,
					`"needs": []`, `"needs": ["entry-except"]`,
				},
				bundle: func(string) string { return bookText(t, doc) },
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
					w.SeedRepo(root, porttest.Repo{Bases: noBases(), Index: map[string]string{
						path.Join(folder, config): "a on\n", path.Join(folder, built): presetKeys,
					}})
					// the plugins lie in the project's folder, as the command line
					// installs and asks them
					p := excepting(w, w.Seed(path.Join(string(root), folder), nil))
					p.Facts.Extends = c.shape // else the scratch folder is the config's own
					at := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
					p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
						at = at.Add(time.Second)
						w.Instant(at)
						for _, r := range in.Have {
							for _, f := range r.Files {
								given = f.Path
							}
						}
						if len(in.Have) > 0 || len(in.Config) == 0 || path.Base(in.Config[0].Path) != config {
							return plugin.PlanResponse{Final: true}, nil
						}
						asked = in.Config[0].Path
						glob = path.Join(path.Dir(asked), built)
						w.SeedRead(glob, nil)
						return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: glob}}}}, nil
					}
					return p
				},
				wrap: func(ports *port.Ports, a *coreapi.ProjectAsk) {
					readsScratch(ports, a)
					top = a.Plugins.Root
					a.Plugins.Root = opened(t, ports.Tree, path.Join(string(a.Plugins.Root), folder))
					askedAt = a.Plugins.Root
					scopes.Steps, a.Plugins.Steps = a.Plugins.Steps, scopes
					a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
				},
			}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			if asked == "" {
				t.Fatalf("the config was not read: %+v", got.NotChecked)
			}
			if given != glob {
				t.Errorf("the plugin was given %q, want %q: %+v", given, glob, got.NotChecked)
			}
			for _, s := range scopes.bound {
				if s.Root != top || s.Folder != askedAt {
					t.Errorf("the steps were bound at %q for %q, want %q for %q", s.Root, s.Folder, top, askedAt)
				}
			}
			if len(scopes.bound) == 0 {
				t.Error("no step was bound")
			}
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, "another file of the project") || strings.Contains(n.Msg, "in the lock") {
					t.Errorf("check said %q", n.Msg)
				}
			}
		})
	}
}
