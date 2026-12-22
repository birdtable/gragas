package coreapi_test

import (
	"context"
	"maps"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const listFile = "book/upstream/lint-a.flat.json"

// upstreamWorld is the preset book with a plugin of lint-a whose read with no
// config answers entries.
func upstreamWorld(t *testing.T, files map[string]string, entries ...plugin.Entry) (*porttest.World, model.Root, coreapi.AuditPlugins) {
	t.Helper()
	// a root a read can run at: absolute
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	all := map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure, "book/sources.yaml": promoteSources,
		"book/language/go/rules/errors.yaml": presetRulesActive(),
		"book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	}
	maps.Copy(all, files)
	root := w.Seed("/repo", all)
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Preset = &plugin.ManifestPreset{Path: "standin.conf", Mark: true}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: entries}, nil
	}
	w.SeedTool("lint-a", model.Found{Path: "/tools/lint-a", Version: "1.4.0"})
	w.SeedStep("lint-a", plugin.Result{Kind: plugin.KindRun})
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	return w, root, coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: root, Command: "preset", Engine: "v0.0.0-test"}
}

func full() []plugin.Entry {
	return []plugin.Entry{{Key: "zeta", On: false}, {Key: "alpha", On: true}}
}

// TestPresetStartsAListOnlyWhereAsked: with no list and none asked for, preset
// reads no tool; asked for, the apply writes every entry with the version read,
// and the notes say how many no rule covers.
// Risk: a plain preset turning a rulebook red with findings nobody asked for.
func TestPresetStartsAListOnlyWhereAsked(t *testing.T) {
	t.Parallel()
	w, root, reads := upstreamWorld(t, nil, full()...)
	ctx := context.Background()
	none, err := coreapi.ReadUpstreamLists(ctx, w.Ports(), root, coreapi.UpstreamAsk{Reads: reads})
	if err != nil || len(none.Notes) != 0 {
		t.Fatalf("unasked: %q, %v", none.Notes, err)
	}
	lists, err := coreapi.ReadUpstreamLists(ctx, w.Ports(), root, coreapi.UpstreamAsk{Reads: reads, Start: "lint-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lists.Notes) != 1 || !strings.Contains(lists.Notes[0], "starts a list of 2 entries, of which no rule covers") {
		t.Errorf("notes %q", lists.Notes)
	}
	c, ref, err := coreapi.PresetWithLists(ctx, w.Ports(), changeAsk(root, "gragas preset"), lists)
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(ctx, ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	got := read(t, w, root, listFile)
	for _, want := range []string{`"version": 2`, `"tool_version": "1.4.0"`, "\"alpha\",\n    \"zeta\""} {
		if !strings.Contains(got, want) {
			t.Errorf("the file lacks %q:\n%s", want, got)
		}
	}
}

// TestAListWithNothingOffIsNotWritten: an answer that names only what is on is
// not a full list, so no file is written and the reason is said.
// Risk: a partial list reading as nothing missing.
func TestAListWithNothingOffIsNotWritten(t *testing.T) {
	t.Parallel()
	w, root, reads := upstreamWorld(t, nil, plugin.Entry{Key: "alpha", On: true})
	lists, err := coreapi.ReadUpstreamLists(context.Background(), w.Ports(), root, coreapi.UpstreamAsk{Reads: reads, Start: "lint-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lists.Notes) != 1 || !strings.Contains(lists.Notes[0], coreapi.OnlyOnReason) {
		t.Fatalf("notes %q", lists.Notes)
	}
	var rep coreapi.PresetReport
	if err := lists.Report(w.Ports(), root, &rep); err != nil || len(rep.Files) != 0 {
		t.Errorf("files %+v, %v, want none to write", rep.Files, err)
	}
}

// TestPresetKeepsAListThatIsThereUpToDate: a list in the tree is read again
// with no flag, its sets kept, and the check names it as differing.
// Risk: a list that stays at the version it was started at.
func TestPresetKeepsAListThatIsThereUpToDate(t *testing.T) {
	t.Parallel()
	old := `{"version":2,"tool":"lint-a","tool_version":"1.0.0","sets":[{"preset":"base","entries":["alpha"]}],"observed":["alpha"]}`
	w, root, reads := upstreamWorld(t, map[string]string{listFile: old}, full()...)
	ctx := context.Background()
	lists, err := coreapi.ReadUpstreamLists(ctx, w.Ports(), root, coreapi.UpstreamAsk{Reads: reads})
	if err != nil {
		t.Fatal(err)
	}
	var rep coreapi.PresetReport
	if err := lists.Report(w.Ports(), root, &rep); err != nil || len(rep.Files) != 1 || rep.Files[0].State != coreapi.PresetDiffers {
		t.Fatalf("check %+v, %v", rep.Files, err)
	}
	c, ref, err := coreapi.PresetWithLists(ctx, w.Ports(), changeAsk(root, "gragas preset"), lists)
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(ctx, ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	got := read(t, w, root, listFile)
	for _, want := range []string{`"tool_version": "1.4.0"`, `"preset": "base"`, `"zeta"`} {
		if !strings.Contains(got, want) {
			t.Errorf("the file lacks %q:\n%s", want, got)
		}
	}
}
