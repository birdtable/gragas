package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// backwards lists the installed plugins in the other order than the port's.
type backwards struct{ port.Plugins }

func (b backwards) List(ctx context.Context, root string) ([]model.PluginRef, error) {
	refs, err := b.Plugins.List(ctx, root)
	slices.Reverse(refs)
	return refs, err
}

// aLint installs a-lint at version, a plugin of lint-a that serves the range
// serves, ranks every pair the same and writes a preset.
func aLint(w *porttest.World, root model.Root, version, serves string) *porttest.StandinPlugin {
	p := servedBy(w, root, "a-lint", version, "lint-a")
	p.Facts.ToolVersions, p.Facts.Extends = serves, true
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
	p.OnRank = func(plugin.RankRequest) (plugin.RankResponse, error) {
		return plugin.RankResponse{Words: []plugin.Word{plugin.WordSame}}, nil
	}
	return p
}

// choices is every path that chooses the plugin of a tool: the world it reads,
// whose tested set names lint-a 2.5.0, and the read.
func choices() map[string]struct {
	world func(*testing.T) (*porttest.World, model.Root)
	read  func(context.Context, port.Ports, model.Root) error
} {
	type choice = struct {
		world func(*testing.T) (*porttest.World, model.Root)
		read  func(context.Context, port.Ports, model.Root) error
	}
	values := func(t *testing.T) (*porttest.World, model.Root) {
		t.Helper()
		return listWorld(t, valueBook())
	}
	return map[string]choice{
		"rank": {values, func(ctx context.Context, p port.Ports, root model.Root) error {
			_, err := coreapi.ListConflicts(ctx, p, root)
			return err
		}},
		"listing": {func(t *testing.T) (*porttest.World, model.Root) {
			t.Helper()
			return listWorld(t, boundBook("    - {name: lint-a, version: 2.5.0}\n"))
		}, func(ctx context.Context, p port.Ports, root model.Root) error {
			_, err := coreapi.ListTools(ctx, p, root)
			return err
		}},
		"preset": {func(t *testing.T) (*porttest.World, model.Root) {
			t.Helper()
			return presetWorldNoPlugin(t, presetRulesActive(), map[string]string{
				"book/rulebook.yaml":                 bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n  min_engine: 0.1.0\n",
				"book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
			})
		}, func(ctx context.Context, p port.Ports, root model.Root) error {
			_, _, err := coreapi.Preset(ctx, p, changeAsk(root, "gragas preset"))
			return err
		}},
		"check": {values, func(ctx context.Context, p port.Ports, root model.Root) error {
			tested := &model.Tested{Tools: []model.Version{{Name: "lint-a", Version: "2.5.0"}}}
			call, _, _ := coreapi.PluginAuditEntries(coreapi.AuditPlugins{Plugins: p.Plugins, Root: root}, tested)("lint-a")
			// The config holds no text, so the read ends once the plugin is chosen.
			_, err := call(ctx, plugin.PlanRequest{Config: []plugin.Config{{Path: "a.json"}}})
			return err
		}},
	}
}

// TestOfTwoVersionsOfAPluginEveryPathOpensTheNewestAlone: with two versions of
// one plugin installed, the rank, the listing, the preset and the check open
// the newest by version order and never the older one, whichever way the
// versions are listed, and also where the older one alone serves the tested
// version. The plants are the first in the list's order, the versions ordered
// as text, and the version the tested set picks. Risk: a check answered by the
// plugin a person has replaced.
func TestOfTwoVersionsOfAPluginEveryPathOpensTheNewestAlone(t *testing.T) {
	t.Parallel()
	const in2, in3 = ">=2.0.0 <3.0.0", ">=3.0.0 <4.0.0"
	for name, v := range map[string]struct{ older, newer, newerServes string }{
		"the text puts the older first":           {"1.2.0", "1.3.0", in2},
		"the text puts the newer first":           {"1.9.0", "1.10.0", in2},
		"the release is newer than its candidate": {"2.0.0-rc.1", "2.0.0", in2},
		"the older alone serves the tested":       {"1.9.0", "1.10.0", in3},
	} {
		for path, c := range choices() {
			for _, back := range []bool{false, true} {
				w, root := c.world(t)
				older, newer := aLint(w, root, v.older, in2), aLint(w, root, v.newer, v.newerServes)
				p := w.Ports()
				if back {
					p.Plugins = backwards{p.Plugins}
				}
				err := c.read(t.Context(), p, root)
				old, _ := older.Opened()
				opened, closed := newer.Opened()
				if old != 0 || opened == 0 || opened != closed {
					t.Errorf("%s, %s, listed backwards %v: %s opened %d times, %s opened %d and closed %d (%v); want the newest alone, and closed",
						name, path, back, v.older, old, v.newer, opened, closed, err)
				}
			}
		}
	}
}

// TestANewestVersionThatDoesNotOpenIsNeverAnsweredForByTheOlder: where the
// newest version of a plugin is not approved, every path ends on it by name
// and opens no older version, approved or not. The plant is a fall back to the
// version that opens. Risk: an answer by another plugin than the one installed
// last, with no word of it.
func TestANewestVersionThatDoesNotOpenIsNeverAnsweredForByTheOlder(t *testing.T) {
	t.Parallel()
	const serves = ">=2.0.0 <3.0.0"
	for path, c := range choices() {
		w, root := c.world(t)
		older, newer := aLint(w, root, "1.9.0", serves), aLint(w, root, "1.10.0", serves)
		newer.OpenErr = port.ErrNotApproved
		err := c.read(t.Context(), w.Ports(), root)
		if un, ok := errors.AsType[*coreapi.UnapprovedPlugin](err); !ok || un.Ref != (model.PluginRef{Name: "a-lint", Version: "1.10.0"}) {
			t.Errorf("%s: %v; want a-lint 1.10.0 named as not approved", path, err)
		}
		if old, _ := older.Opened(); old != 0 {
			t.Errorf("%s: 1.9.0 was opened %d times in place of 1.10.0", path, old)
		}
	}
}

// TestTwoVersionsWithNoOrderEndEveryPathNamingBoth: two versions of one plugin
// that version order does not tell apart, one no semver version or two of one
// precedence, end every path with both named and neither opened. The plant is
// taking either. Risk: which plugin answers decided by how a version is spelled.
func TestTwoVersionsWithNoOrderEndEveryPathNamingBoth(t *testing.T) {
	t.Parallel()
	for _, v := range [][2]string{{"02.0.0", "1.0.0"}, {"1.0.0+a", "1.0.0+b"}} {
		for path, c := range choices() {
			w, root := c.world(t)
			one, two := aLint(w, root, v[0], ">=2.0.0 <3.0.0"), aLint(w, root, v[1], ">=2.0.0 <3.0.0")
			err := c.read(t.Context(), w.Ports(), root)
			if err == nil || !strings.Contains(err.Error(), v[0]) || !strings.Contains(err.Error(), v[1]) || !errors.Is(err, coreapi.ErrNotReady) {
				t.Errorf("%s: %v; want the end not ready, naming %s and %s", path, err, v[0], v[1])
			}
			a, _ := one.Opened()
			b, _ := two.Opened()
			if a+b != 0 {
				t.Errorf("%s: %s opened %d times and %s %d; want neither", path, v[0], a, v[1], b)
			}
		}
	}
}

// TestListPluginsSaysWhichVersionIsNoLongerUsed: of two versions of one
// plugin, the row of the older one says that no command uses it and which
// version is used; the newest has no note, and neither has another plugin.
// Risk: a plugin a person believes is in use, and is not.
func TestListPluginsSaysWhichVersionIsNoLongerUsed(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	var b porttest.Bundles
	for _, r := range []model.PluginRef{{Name: "alpha", Version: "1.10.0"}, {Name: "alpha", Version: "1.9.0"}, {Name: "zed", Version: "1.0.0"}} {
		b.Put("r", r, listManifest(r.Name, r.Version), listWasm())
	}
	got, err := coreapi.ListPlugins(t.Context(), &b, w.Ports().Trust, "r")
	if err != nil || len(got.Rows) != 3 {
		t.Fatalf("ListPlugins = %+v, %v; want three rows", got, err)
	}
	for _, r := range got.Rows {
		want := ""
		if r.Name == "alpha" && r.Version == "1.9.0" {
			want = "not used: alpha 1.10.0 is installed, and the newest version is the one every command uses"
		}
		if r.Note != want {
			t.Errorf("the note of %s %s is %q, want %q", r.Name, r.Version, r.Note, want)
		}
	}
}
