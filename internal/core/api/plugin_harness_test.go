package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// harnessManifest is a manifest of a fixture harness, which is no real one.
func harnessManifest(name, v string) []byte {
	return []byte(`{"contract": 4, "needs": [], "kind": "harness", "name": "` + name + `", "version": "` + v + `", ` +
		`"harness": {"folder": ".harness/rules", "index": "INDEX.md", "file_pattern": {"field": "paths", "form": "list"}, ` +
		`"hook": {"file": ".harness/settings.json", "event": "BeforeEdit", "matcher": "Edit|Write", "argv": ["gragas", "query", "{query}", "--file-at", "tool_input.file_path", "--hook"]}}, ` +
		`"wasm": "` + string(digest.Prefixed(listWasm())) + `"}` + "\n")
}

// harnessWorld is a project and a lock of the harness named fixture 1.0.0.
func harnessWorld(t *testing.T) (*porttest.World, model.Root, *porttest.Bundles) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("/p", map[string]string{"a.txt": "a"})
	var b porttest.Bundles
	b.Put(string(root), model.PluginRef{Name: "fixture", Version: "1.0.0"}, harnessManifest("fixture", "1.0.0"), listWasm())
	return w, root, &b
}

// TestAHarnessApprovalShowsWhereItWritesAndTheHookLine: no program and no
// grant, the folder, and the line a person will be asked to add.
func TestAHarnessApprovalShowsWhereItWritesAndTheHookLine(t *testing.T) {
	t.Parallel()
	w, root, b := harnessWorld(t)
	ctx, p := context.Background(), w.Ports()
	got, err := coreapi.ShowPlugin(ctx, b, p.Trust, p.Tree, root, "fixture")
	if err != nil {
		t.Fatalf("ShowPlugin = %v", err)
	}
	h := got.Harness
	if h == nil || h.Folder != ".harness/rules" || h.Index != "INDEX.md" || h.Hook.File != ".harness/settings.json" || h.Hook.Event != "BeforeEdit" || h.Hook.Matcher != "Edit|Write" ||
		strings.Join(h.Hook.Argv, " ") != "gragas query {query} --file-at tool_input.file_path --hook" {
		t.Fatalf("harness = %+v", h)
	}
	if h.FilePattern.Field != "paths" || h.FilePattern.Form != "list" {
		t.Errorf("file pattern = %+v, want the field paths as a list", h.FilePattern)
	}
	if got.Tool != "" || len(got.Grants) != 0 || len(got.Builds) != 0 || got.Approved || !got.Digest.Formed() || !got.GrantsDigest.Formed() {
		t.Errorf("ShowPlugin = %+v, want no tool and no grant, not approved", got)
	}
	if done, err := coreapi.PluginApprove(ctx, withBundles(p, b), root, "fixture", got.Digest); err != nil || !done.Recorded {
		t.Fatalf("PluginApprove = %+v, %v", done, err)
	}
}

// TestAHarnessWithAFolderThatLeavesTheProjectIsNotApproved: the folder, or the
// hook's file, behind a link records nothing.
func TestAHarnessWithAFolderThatLeavesTheProjectIsNotApproved(t *testing.T) {
	t.Parallel()
	for name, link := range map[string][2]string{
		"the folder is a link out":    {".harness/rules", "../../elsewhere"},
		"the folder is a link inside": {".harness/rules", "../other"},
		"its parent is a link":        {".harness", "other"},
		"the hook's file is a link":   {".harness/settings.json", "../a.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, b := harnessWorld(t)
			w.Link(root, link[0], link[1])
			ctx, p := context.Background(), w.Ports()
			read, err := b.Read(ctx, string(root), model.PluginRef{Name: "fixture", Version: "1.0.0"})
			if err != nil {
				t.Fatal(err)
			}
			_, err = coreapi.PluginApprove(ctx, withBundles(p, b), root, "fixture", read.Read)
			if !errors.Is(err, port.ErrManifest) || !coreapi.PluginRefused(err) || !strings.Contains(err.Error(), ".harness") {
				t.Errorf("PluginApprove = %v, want a refusal naming the path", err)
			}
			if ok, _ := p.Trust.Approved(ctx, read.Read); ok {
				t.Error("the refused harness was recorded")
			}
		})
	}
}

// TestAnApprovalNeverCrossesKinds: an approval is of the bundle's bytes, so
// one of a tool covers no harness of the same name, nor the other way round.
func TestAnApprovalNeverCrossesKinds(t *testing.T) {
	t.Parallel()
	ref := model.PluginRef{Name: "fixture", Version: "1.0.0"}
	tool, harness := listManifest("fixture", "1.0.0"), harnessManifest("fixture", "1.0.0")
	for name, pair := range map[string][2][]byte{"tool then harness": {tool, harness}, "harness then tool": {harness, tool}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, b := harnessWorld(t)
			ctx, p := context.Background(), w.Ports()
			b.Put(string(root), ref, pair[0], listWasm())
			shown, err := coreapi.ShowPlugin(ctx, b, p.Trust, p.Tree, root, "fixture")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := coreapi.PluginApprove(ctx, withBundles(p, b), root, "fixture", shown.Digest); err != nil {
				t.Fatal(err)
			}
			b.Put(string(root), ref, pair[1], listWasm())
			after, err := coreapi.ShowPlugin(ctx, b, p.Trust, p.Tree, root, "fixture")
			if err != nil || after.Approved || after.Digest == shown.Digest {
				t.Errorf("the other kind = %+v, %v; want not approved", after, err)
			}
			list, err := coreapi.ListPlugins(ctx, b, p.Trust, root)
			if err != nil || len(list.Rows) != 1 || list.Rows[0].Approved {
				t.Errorf("list = %+v, %v; want one row not approved", list, err)
			}
		})
	}
}

// TestPluginListShowsAHarnessAsOne: a harness's row says so and has no note.
func TestPluginListShowsAHarnessAsOne(t *testing.T) {
	t.Parallel()
	w, root, b := harnessWorld(t)
	got, err := coreapi.ListPlugins(context.Background(), b, w.Ports().Trust, root)
	if err != nil || len(got.Rows) != 1 || !got.Rows[0].Harness || got.Rows[0].Tool != "" || got.Rows[0].Note != "" {
		t.Errorf("ListPlugins = %+v, %v; want a harness row with no note", got, err)
	}
}

// harnessInstalled is plugins as the host opens them, holding one harness: it
// refuses what the tool's judge refuses.
type harnessInstalled struct {
	port.Plugins
	b    *porttest.Bundles
	root model.Root
}

func (h harnessInstalled) List(ctx context.Context, root string) ([]model.PluginRef, error) {
	return h.b.List(ctx, string(h.root))
}

func (h harnessInstalled) Open(ctx context.Context, _ string, ref model.PluginRef) (port.Plugin, error) {
	bundle, err := h.b.Read(ctx, string(h.root), ref)
	if err != nil {
		return nil, err
	}
	if _, err := pluginbundle.Judge(ref, bundle); err != nil {
		return nil, err
	}
	// As the host answers a tool nobody approved.
	return nil, port.ErrNotApproved
}

// TestAHarnessIsPassedOverOnlyWhereEveryVersionOfItsNameIsOne: a lock two
// branches merged can hold a tool under an older version of a harness.
// Risk: the tool is gone without a word, and its check stops checking.
func TestAHarnessIsPassedOverOnlyWhereEveryVersionOfItsNameIsOne(t *testing.T) {
	t.Parallel()
	_, root, b := harnessWorld(t)
	b.Put(string(root), model.PluginRef{Name: "fixture", Version: "1.0.0"}, listManifest("fixture", "1.0.0"), listWasm())
	b.Put(string(root), model.PluginRef{Name: "fixture", Version: "2.0.0"}, harnessManifest("fixture", "2.0.0"), listWasm())
	_, err := coreapi.ChosenPlugins(context.Background(), harnessInstalled{b: b, root: root}, root, nil)
	if !errors.Is(err, plugins.ErrOtherKind) || !strings.Contains(err.Error(), "2.0.0 as a harness") || !strings.Contains(err.Error(), "1.0.0 as a tool") {
		t.Errorf("chosen plugins of a mixed lock = %v, want ErrOtherKind naming both", err)
	}
}

// TestAHarnessInTheLockIsPassedOverByWhatLooksForTools: a command that
// serves tools goes on with a harness locked beside them.
func TestAHarnessInTheLockIsPassedOverByWhatLooksForTools(t *testing.T) {
	t.Parallel()
	_, root, b := harnessWorld(t)
	got, err := coreapi.ChosenPlugins(context.Background(), harnessInstalled{b: b, root: root}, root, nil)
	if err != nil || len(got) != 0 {
		t.Errorf("chosen plugins = %v, %v; want none and no error", got, err)
	}
}

// TestAHarnessUpgradeSaysWhatMoved: it runs no program, and each place or
// word of the hook's line that moved is said before the yes.
func TestAHarnessUpgradeSaysWhatMoved(t *testing.T) {
	t.Parallel()
	of := func(version, folder, event string) *modelplugin.Harness {
		var h modelplugin.Harness
		h.Name, h.Version = "fixture", version
		h.Harness.Folder, h.Harness.Index = folder, "INDEX.md"
		h.Harness.Hook = &modelplugin.Hook{File: ".harness/settings.json", Event: event, Argv: []string{"gragas", "query", "{query}"}}
		return &h
	}
	next := of("1.1.0", ".other", "BeforeEdit")
	next.Harness.FilePattern = &modelplugin.FilePattern{Field: "globs", Form: "string"}
	u := plugins.UpgradePlan{Old: model.PluginRef{Name: "fixture", Version: "1.0.0"}, OldHarness: of("1.0.0", ".harness/rules", "BeforeEdit"), NewHarness: next}
	lines, err := coreapi.UpgradeLines(u)
	got := strings.Join(lines, "\n")
	if !strings.Contains(got, "pattern field changed: globs (was (none))") && !strings.Contains(got, "pattern field changed: globs (was none)") {
		t.Errorf("lines = %s, want the changed pattern field", got)
	}
	if err != nil || !strings.Contains(got, "it runs no program") || !strings.Contains(got, "the folder changed: .other (was .harness/rules)") || strings.Contains(got, "event changed") {
		t.Errorf("lines = %s, %v", got, err)
	}
}
