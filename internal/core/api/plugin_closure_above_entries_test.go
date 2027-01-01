package coreapi

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestADotfileNameHasNoExtensionAboveTheConfig: a config name whose only dot is
// its first gives no extension, so no file above is given for it.
func TestADotfileNameHasNoExtensionAboveTheConfig(t *testing.T) {
	t.Parallel()
	m := plugin.Tool{Tool: "lint-a", Config: &plugin.ToolConfig{Files: []string{".toolrc"}}}
	a := aboveFor(nil, "", m, model.Sandboxed)
	if why := a.kind(".toolrc"); !strings.Contains(why, "extension") {
		t.Errorf(".toolrc above the config: %q, want a refusal for its extension", why)
	}
}

// oneRead is a plugin that asks for one file and keeps what its entries call
// finds in the scratch folder.
type oneRead struct {
	port.Plugin
	m     plugin.Tool
	glob  string
	w     *porttest.World
	told  *string
	given *bool
}

func (p oneRead) Manifest() plugin.Tool { return p.m }

func (p oneRead) Plan(context.Context, plugin.PlanRequest) (plugin.PlanResponse, error) {
	return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: p.glob}}}, Final: true}, nil
}

func (p oneRead) Entries(_ context.Context, q plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	*p.told = q.Config[0].Path
	// the world's own look, since a Tree holds the folder it read open
	_, *p.given = p.w.File(model.Root(*q.Scratch), p.glob)
	return plugin.EntriesResponse{}, nil
}

// kept is the fake's sandbox with the folder left where it is: the fake refuses
// to release one the mirror opened through the Tree, which the read's own
// release is not what this test is about.
type kept struct{ port.Sandbox }

func (kept) Release(model.Scratch) error { return nil }

// emptySteps binds a runner that reads nothing of its own.
type emptySteps struct{ port.Steps }

func (emptySteps) Bind(context.Context, plugin.Scope) (port.StepRunner, error) {
	return emptyRunner{}, nil
}

type emptyRunner struct{ silentRunner }

func (emptyRunner) Tool() model.Found         { return model.Found{Version: "1.0.0"} }
func (emptyRunner) Granted(plugin.Step) error { return nil }
func (emptyRunner) LeftOut() []string         { return nil }

// TestAReadOfAPackagesConfigReadsAboveIt: a whole read, with the lock as a
// file, for a config in pkg/a of a tool that extends files and loads no code.
func TestAReadOfAPackagesConfigReadsAboveIt(t *testing.T) {
	t.Parallel()
	const built = ".gragas/presets/lint-a/base.json"
	lock, err := project.WriteLockRecord(model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     "house",
			Version:     "1.4.0",
			Commit:      strings.Repeat("ab", 20),
			Fingerprint: "SHA256:abc",
			Files:       []model.LockFile{},
			Plugins:     []model.LockPlugin{},
		}},
		Format:  project.LockFormat,
		Written: []model.WrittenFile{},
		Tools:   []model.LockFile{{Path: built, Digest: digest.Prefixed([]byte("{}"))}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, glob, deps, refused string
	}{
		{name: "the built file, with dependencies", glob: built, deps: "node_modules"},
		{name: "a script above, at the isolated level", glob: "base.js", refused: "isolated"},
		{name: "an untracked file of the installed packages", glob: "node_modules/y/y.json", deps: "node_modules", refused: "installed packages"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"pkg/a/a.json": "{}", "pkg/a/node_modules/x/x.json": "{}", "base.js": "js",
				built: "{}", project.LockPath: string(lock), "node_modules/y/y.json": "{}",
			}
			w := porttest.NewWorld(t)
			root := w.Seed("/repo", files)
			tracked := []string{"pkg/a/a.json", "base.js", built, project.LockPath}
			w.Track(root, tracked...)
			index := maps.Clone(files)
			delete(index, "node_modules/y/y.json")
			w.SeedRepo(root, porttest.Repo{Index: index})
			ports := w.Ports()
			no, yes := false, true
			m := plugin.Tool{Tool: "lint-a", Extends: true, ConfigLoadsCode: &no,
				Config: &plugin.ToolConfig{Files: []string{"a.json", "x.js"}, Project: &yes}}
			if c.deps != "" {
				m.ResolveFrom = &c.deps
			}
			var told string
			var given bool
			r := pluginRead{root: root, tree: ports.Tree, writer: ports.Writer, sandbox: kept{ports.Sandbox}, steps: emptySteps{},
				history: func() (port.History, error) { return ports.History, nil }, reads: NewReads(ports.Lock)}
			p := oneRead{m: m, glob: c.glob, w: w, told: &told, given: &given}
			_, err := r.entries(t.Context(), p, "lint-a", plugin.TargetSource, "pkg/a/a.json", []byte("{}"))
			if c.refused != "" {
				if err == nil || !strings.Contains(err.Error(), c.refused) {
					t.Fatalf("read = %v, want a refusal that says %q", err, c.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if told != "pkg/a/a.json" || !given {
				t.Errorf("the config is told as %q and the built file given = %v, want pkg/a/a.json and true", told, given)
			}
			if got := w.Prepared[0].Resolve.Path; got != "pkg/a/node_modules" {
				t.Errorf("the dependencies are linked at %q, want pkg/a/node_modules", got)
			}
		})
	}
}
