package coreapi

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// shippedPlugin adds tool's plugin at version to files. Its manifest names
// tool, and extra stands before its module's digest.
func shippedPlugin(files map[string]string, tool, version, extra string) {
	at := path.Join(folderPlugins, tool, version)
	mod := "\x00asm\x01\x00\x00\x00"
	files[at+"/plugin.wasm"] = mod
	files[at+"/plugin.json"] = `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "` + version + `", "tool": "` + tool +
		`", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], "delivery": "place", "extends": false, "place": ["standin.conf"], ` +
		`"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "warning": false, ` + extra +
		`"programs": [{"id": "` + tool + `", "path": "bin/x", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
}

// TestOnlyTheReleasesOwnOneManifestNamesAToolsConfig: a tool is named by the
// one manifest the release's list holds for it.
// One that is refused is handed on with its tool's name, but for a tool whose
// plugin was opened.
// Planted failures: one of two versions answers, a changed manifest is read, or
// a refusal is dropped, or said of a tool that answers for itself.
func TestOnlyTheReleasesOwnOneManifestNamesAToolsConfig(t *testing.T) {
	t.Parallel()
	const config = `"config": {"files": ["standin.yml"], "beside": ["package.json"]}, `
	files := map[string]string{}
	shippedPlugin(files, "kept", "1.0.0", config)
	shippedPlugin(files, "twice", "1.0.0", config)
	shippedPlugin(files, "twice", "1.1.0", config)
	shippedPlugin(files, "changed", "1.0.0", config)
	w := porttest.NewWorld(t)
	got := &pinnedRelease{}
	for _, at := range slices.Sorted(maps.Keys(files)) {
		got.held.List.Files = append(got.held.List.Files, release.Entry{Path: at, Digest: digest.Hex([]byte(files[at]))})
	}
	files["plugins/changed/1.0.0/plugin.json"] += " "
	got.held.Root = w.Seed("released", files)
	out, refused := releasedManifests(w.Ports().Tree, got)
	if names := slices.Sorted(maps.Keys(out)); !slices.Equal(names, []string{"kept"}) {
		t.Errorf("named %v, want kept alone", names)
	}
	if len(refused) != 1 || refused[0].tool != "changed" {
		t.Errorf("refused %v, want the changed one alone", refused)
	}
	bound := maps.Clone(out)
	bound["changed"] = bound["kept"]
	for name, c := range map[string]struct {
		broken  bool
		bound   bool
		want    int
		refused int
	}{
		"not installed":                    {want: 1, refused: 1},
		"installed answers for itself":     {bound: true},
		"another failed for another cause": {broken: true},
	} {
		held := bound
		if !c.bound {
			held = nil
		}
		absent, bad := absentManifests(w.Ports().Tree, got, held, c.broken)
		if len(absent) != c.want || len(bad) != c.refused {
			t.Errorf("%s: %d absent and %d refused, want %d and %d", name, len(absent), len(bad), c.want, c.refused)
		}
	}
	all, added := withReleased(out, []audit.Source{{Tool: "other"}})
	if len(all) != 2 || !added["kept"] {
		t.Errorf("sources %+v, added %v", all, added)
	}
	if _, again := withReleased(out, []audit.Source{{Tool: "kept"}}); len(again) != 0 {
		t.Errorf("a tool with a row of its own was added: %v", again)
	}
}

// TestOnlyAYAMLKeysRowGivesWayToAHeldPlugin: a yaml-keys row goes where the
// release holds a plugin of its tool that names a config, or one that cannot be
// read, and status then finds the tool by that config. A row of another kind, a
// plugin that names no config and a tool with none each keep the row. A
// no-config row goes the same way, and to a plugin that reads the file it
// places as well.
//
// Risk: a reader falls silent with nothing in its place, or a plugin nobody can
// read leaves the weaker row judging.
// Planted: the kind not asked, the config not asked, the refused passed over, or
// a no-config row that stays beside its plugin or goes with none held.
func TestOnlyAYAMLKeysRowGivesWayToAHeldPlugin(t *testing.T) {
	t.Parallel()
	named := plugin.Tool{Config: &plugin.ToolConfig{Files: []string{"a.yml"}}}
	held := map[string]plugin.Tool{"named": named, "other-kind": named, "unnamed": {}, "flags": {}}
	rows := []audit.Source{
		{Tool: "named", Kind: audit.KindYAMLKeys}, {Tool: "other-kind", Kind: audit.KindEntries}, {Tool: "unnamed", Kind: audit.KindYAMLKeys},
		{Tool: "refused", Kind: audit.KindYAMLKeys}, {Tool: "not-held", Kind: audit.KindYAMLKeys},
		{Tool: "flags", Kind: audit.KindNoConfig}, {Tool: "flags-refused", Kind: audit.KindNoConfig}, {Tool: "flags-not-held", Kind: audit.KindNoConfig},
	}
	left := givingWay(rows, held, []refusedManifest{{tool: "refused"}, {tool: "flags-refused"}})
	var tools []string
	for _, s := range left {
		tools = append(tools, s.Tool)
	}
	if want := []string{"other-kind", "unnamed", "not-held", "flags-not-held"}; !slices.Equal(tools, want) {
		t.Errorf("the rows left are of %v, want %v", tools, want)
	}
	if _, added := withReleased(held, left); !added["named"] || len(added) != 1 {
		t.Errorf("status finds %v by the release, want named alone", added)
	}
	if len(rows) != 8 || rows[0].Tool != "named" {
		t.Errorf("the rows given were changed: %+v", rows)
	}
}

// TestAToolIsDroppedOnlyWhereNoUnitKeepsIt: the row that says a tool's plugin
// is missing stays while one unit asks for the tool.
// Planted failure: the first unit that leaves the tool out drops its row.
func TestAToolIsDroppedOnlyWhereNoUnitKeepsIt(t *testing.T) {
	t.Parallel()
	lint := audit.Binding{Rule: "base.errors.1", Tool: "golangci-lint", Key: "errcheck"}
	both := scoped{inUnit: [][]audit.Binding{{lint}, {lint}}}
	among := map[string]bool{"golangci-lint": true}
	for name, c := range map[string]struct {
		after   [][]audit.Binding
		dropped bool
	}{
		"one unit keeps it": {after: [][]audit.Binding{nil, {lint}}},
		"no unit keeps it":  {after: [][]audit.Binding{nil, nil}, dropped: true},
	} {
		if got := droppedEverywhere(among, both, scoped{inUnit: c.after})["golangci-lint"]; got != c.dropped {
			t.Errorf("%s: dropped %v, want %v", name, got, c.dropped)
		}
	}
}

// TestAPluginAfterTheFirstThatFailsForAnotherCauseIsSeen: opening states the
// first failure, and one behind it that is not a plugin left uninstalled marks
// it.
// Planted failure: an unapproved plugin behind a missing one leaves tools out.
func TestAPluginAfterTheFirstThatFailsForAnotherCauseIsSeen(t *testing.T) {
	t.Parallel()
	missing := port.ErrNotInstalled
	for name, c := range map[string]struct {
		rest   []error
		broken bool
	}{
		"none after":          {},
		"later ones missing":  {rest: []error{nil, missing}},
		"a later one refused": {rest: []error{missing, errors.New("not approved")}, broken: true},
	} {
		got := withRest(missing, c.rest)
		if broken := brokenBy(eachFailure(got)); broken != c.broken {
			t.Errorf("%s: broken %v, want %v", name, broken, c.broken)
		}
		if !errors.Is(got, missing) {
			t.Errorf("%s: %v no longer reads as the first", name, got)
		}
	}
}

// unordered holds a plugin that is not installed, and behind it one whose
// newest version cannot be told.
type unordered struct{ port.Plugins }

func (unordered) List(context.Context, string) ([]model.PluginRef, error) {
	return []model.PluginRef{{Name: "lint", Version: "1.0.0"}, {Name: "two", Version: "01.0.0"}, {Name: "two", Version: "1.0.0"}}, nil
}

func (unordered) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return nil, port.ErrNotInstalled
}

// TestAPluginWhoseNewestIsNotToldKeepsEveryTool: it is never opened, so what
// it serves is not known.
// Planted failure: a missing plugin before it leaves tools out.
func TestAPluginWhoseNewestIsNotToldKeepsEveryTool(t *testing.T) {
	t.Parallel()
	_, _, err := choosePlugins(t.Context(), unordered{}, "/proj", nil)
	if !brokenBy(eachFailure(err)) || !errors.Is(err, port.ErrNotInstalled) {
		t.Errorf("got %v, want the first failure, and every tool kept", err)
	}
}

// untoldAhead holds a plugin whose newest version cannot be told, and behind it one
// of another contract.
type untoldAhead struct{ unordered }

func (untoldAhead) List(context.Context, string) ([]model.PluginRef, error) {
	return []model.PluginRef{{Name: "two", Version: "01.0.0"}, {Name: "two", Version: "1.0.0"}, {Name: "zzz", Version: "1.0.0"}}, nil
}

func (untoldAhead) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return nil, port.ErrContract
}

// Risk: check says it names every plugin that does not open, and stops at one
// whose newest version cannot be told.
func TestAPluginBehindOneWhoseNewestIsNotToldIsNamed(t *testing.T) {
	t.Parallel()
	_, _, err := choosePlugins(t.Context(), untoldAhead{}, "/proj", nil)
	var said []string
	for _, each := range eachFailure(err) {
		said = append(said, each.Error())
	}
	if all := strings.Join(said, "\n"); len(said) != 2 || !strings.Contains(all, "zzz 1.0.0") || !strings.Contains(all, "two") {
		t.Errorf("said %q, want the plugin behind and the one not told", said)
	}
}
