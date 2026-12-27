package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// judgedPlugins is plugins as the host opens them, each bundle of b judged
// before the plugin installed under its ref is opened.
type judgedPlugins struct {
	port.Plugins
	b *porttest.Bundles
}

func (j judgedPlugins) List(ctx context.Context, root string) ([]model.PluginRef, error) {
	return j.b.List(ctx, root)
}

func (j judgedPlugins) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	b, err := j.b.Read(ctx, root, ref)
	if err != nil {
		return nil, err
	}
	if _, err := pluginbundle.Judge(ref, b); err != nil {
		return nil, err
	}
	return j.Plugins.Open(ctx, root, ref)
}

// shipsTool is the tool of the plugin these releases ship beside a harness's.
const shipsTool = "golangci-lint"

// harnessShipped plans a release of a rulebook whose lock names the harness
// fixture 1.0.0, approved here, after change has edited its bundles.
func harnessShipped(t *testing.T, change func(b *porttest.Bundles, root string)) (coreapi.ReleasePlan, error) {
	t.Helper()
	return harnessPlanned(t, nil, change)
}

// harnessPlanned is harnessShipped after the release whose folder holds
// previous, nil for a first release.
func harnessPlanned(t *testing.T, previous map[string]string, change func(b *porttest.Bundles, root string)) (coreapi.ReleasePlan, error) {
	t.Helper()
	w, ask := ownerWorld(t, "package wrap\n")
	if previous != nil {
		w.Seed("/releases/last", previous)
		ask.Previous = "/releases/last"
	}
	b, root := &porttest.Bundles{}, string(ask.Root)
	b.Put(root, model.PluginRef{Name: "fixture", Version: "1.0.0"}, harnessManifest("fixture", "1.0.0"), listWasm())
	if change != nil {
		change(b, root)
	}
	tool := porttest.NewStandinPlugin()
	tool.Facts.Name, tool.Facts.Tool, tool.Facts.Extends = shipsTool, shipsTool, true
	buildsText(tool, standinBuild(false), "a\n")
	w.PluginsOf().Install(root, model.PluginRef{Name: shipsTool, Version: "2.0.0"}, tool)
	p := withBundles(w.Ports(), b)
	p.Plugins = judgedPlugins{Plugins: p.Plugins, b: b}
	// approved as it was before a test's change of its files, by its lock
	held, err := b.Read(t.Context(), root, model.PluginRef{Name: "fixture", Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Trust.Approve(t.Context(), model.Approval{Digest: held.Locked, Ref: "fixture@1.0.0", Grants: held.Locked}); err != nil {
		t.Fatal(err)
	}
	return coreapi.PlanRelease(t.Context(), p, ask)
}

// pluginsIn is the path of each file of plan below plugins/.
func pluginsIn(plan coreapi.ReleasePlan) []string {
	var out []string
	for _, f := range plan.Files {
		if strings.HasPrefix(f.Path, "plugins/") {
			out = append(out, f.Path)
		}
	}
	return out
}

// TestAReleaseShipsEachHarnessPluginOfItsLock: a harness's plugin serves no
// tool, and the release holds its manifest and module all the same, beside a
// tool's, at the digest of the lock. The plan names it and says it is off.
//
// Risk: a project is told that its release ships no harness, which the lock of
// the rulebook names. Planted: the harness passed over, as by all that looks for
// tools.
func TestAReleaseShipsEachHarnessPluginOfItsLock(t *testing.T) {
	t.Parallel()
	got, err := harnessShipped(t, func(b *porttest.Bundles, root string) {
		b.Put(root, model.PluginRef{Name: shipsTool, Version: "1.0.0"}, listManifest(shipsTool, "1.0.0"), listWasm())
		b.Put(root, model.PluginRef{Name: shipsTool, Version: "2.0.0"}, listManifest(shipsTool, "2.0.0"), listWasm())
	})
	if err != nil || got.Fingerprint == "" {
		t.Fatalf("PlanRelease: fingerprint %q, refused %v, %v; want a release to write", got.Fingerprint, got.Refused, err)
	}
	want := []string{"plugins/fixture/1.0.0/plugin.json", "plugins/fixture/1.0.0/plugin.wasm", "plugins/golangci-lint/2.0.0/plugin.json", "plugins/golangci-lint/2.0.0/plugin.wasm"}
	if has := pluginsIn(got); !slices.Equal(has, want) {
		t.Errorf("the release ships %q, want %q", has, want)
	}
	const told = "the release ships the harness plugin fixture 1.0.0, which is off in a project until the project opts in"
	if n := strings.Count(strings.Join(got.Told, "\n"), "harness plugin"); n != 1 || !slices.Contains(got.Told, told) {
		t.Errorf("the plan tells %q, want once %q", got.Told, told)
	}
}

// TestAHarnessPluginNobodyApprovedIsNotReleased: the lock and the bundle agree,
// and nobody on this machine approved it, so there is no release and the line
// that approves it is given.
//
// Risk: a release hands on a plugin nobody read. Planted: the approval not asked
// for, since nothing opens the plugin.
func TestAHarnessPluginNobodyApprovedIsNotReleased(t *testing.T) {
	t.Parallel()
	got, err := harnessShipped(t, func(b *porttest.Bundles, root string) {
		b.Put(root, model.PluginRef{Name: "other", Version: "1.0.0"}, harnessManifest("other", "1.0.0"), listWasm())
	})
	u, ok := errors.AsType[*coreapi.UnapprovedPlugin](err)
	if !ok || u.Ref.Name != "other" || !errors.Is(err, port.ErrNotApproved) || got.Fingerprint != "" {
		t.Fatalf("PlanRelease: fingerprint %q, %v; want the plugin other not approved", got.Fingerprint, err)
	}
	if line, ok := coreapi.PluginNext(err); !ok || line != "gragas plugin approve other@1.0.0" {
		t.Errorf("the next line is %q", line)
	}
}

// TestAHarnessPluginAProjectCouldNotHoldIsRefused: a release is not made of a
// harness's plugin whose files are not the lock's, that cannot be judged, that
// holds a file the release leaves out, or that shares its name.
//
// Risk: a project's row holds another digest than the one approved, or a harness
// is gone from the release without a word. Planted: each guard taken out.
func TestAHarnessPluginAProjectCouldNotHoldIsRefused(t *testing.T) {
	t.Parallel()
	ref, older := model.PluginRef{Name: "fixture", Version: "1.0.0"}, model.PluginRef{Name: shipsTool, Version: "1.0.0"}
	served := func(b *porttest.Bundles, root string) {
		b.Put(root, model.PluginRef{Name: shipsTool, Version: "2.0.0"}, listManifest(shipsTool, "2.0.0"), listWasm())
	}
	for name, c := range map[string]struct {
		change  func(b *porttest.Bundles, root string)
		want    string
		refusal bool
	}{
		"its module changed": {change: func(b *porttest.Bundles, root string) {
			if err := b.Change(root, ref, []byte("another module")); err != nil {
				t.Error(err)
			}
		}, want: "fixture 1.0.0"},
		"it holds another file": {change: func(b *porttest.Bundles, root string) {
			b.Put(root, ref, harnessManifest("fixture", "1.0.0"), listWasm(), model.File{Path: "README.md", Data: []byte("a\n")})
		}, want: "the harness plugin fixture 1.0.0 holds README.md", refusal: true},
		"two versions": {change: func(b *porttest.Bundles, root string) {
			b.Put(root, model.PluginRef{Name: "fixture", Version: "2.0.0"}, harnessManifest("fixture", "2.0.0"), listWasm())
		}, want: "the lock names 2 plugins of the name fixture", refusal: true},
		"the name of a tool's plugin": {change: func(b *porttest.Bundles, root string) {
			served(b, root)
			b.Put(root, older, harnessManifest(shipsTool, "1.0.0"), listWasm())
		}, want: "the lock names 2 plugins of the name golangci-lint", refusal: true},
		"one that cannot be judged under a tool's name": {change: func(b *porttest.Bundles, root string) {
			served(b, root)
			b.Put(root, older, []byte("{}\n"), listWasm())
		}, want: "the plugin golangci-lint 1.0.0 cannot be told from a harness's"},
		"a harness of another contract": {change: func(b *porttest.Bundles, root string) {
			man := strings.Replace(string(harnessManifest("fixture", "1.0.0")), `"contract": 4`, `"contract": 3`, 1)
			b.Put(root, ref, []byte(man), listWasm())
		}, want: "plugin.json of fixture 1.0.0 is of contract 3, and this gragas reads contract 4"},
		"a tool of another contract": {change: func(b *porttest.Bundles, root string) {
			man := strings.Replace(string(listManifest(shipsTool, "2.0.0")), `"contract":4`, `"contract":3`, 1)
			man = strings.Replace(man, `"contract": 4`, `"contract": 3`, 1)
			b.Put(root, model.PluginRef{Name: shipsTool, Version: "2.0.0"}, []byte(man), listWasm())
		}, want: "plugin.json of golangci-lint 2.0.0 is of contract 3, and this gragas reads contract 4"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := harnessShipped(t, c.change)
			if err == nil || got.Fingerprint != "" || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("PlanRelease: fingerprint %q, %v; want %q", got.Fingerprint, err, c.want)
			}
			if _, ok := errors.AsType[*release.Refusal](err); ok != c.refusal {
				t.Errorf("PlanRelease: a refusal of the release %v, want %v: %v", ok, c.refusal, err)
			}
		})
	}
}
