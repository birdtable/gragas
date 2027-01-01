package coreapi_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARowAboutAPlaceDoesNotStopTheRecord: every plugin opened and extends a
// preset, so each rule of the pinned release that fills from a place is said as
// not held: the record is written, with nothing held by that entry. Where the
// release refuses the pin's places, no record is written and the row says that.
//
// Risk: status has no count, or an old one, for a project with a place.
// Planted: the rows about places taken for plugins that did not open.
func TestARowAboutAPlaceDoesNotStopTheRecord(t *testing.T) {
	t.Parallel()
	got := checkedWithPlace(t, "")
	if !strings.Contains(placeRows(got), "extends a preset") {
		t.Fatalf("no row about the place:\n%s", placeRows(got))
	}
	if got.Holds == nil || got.Holds.Held != 0 {
		t.Errorf("the record is %+v; want one with nothing held\n%s", got.Holds, placeRows(got))
	}
	got = checkedWithPlace(t, `"places":{"nowhere":["a/**"]},`)
	const why = holdsName + " was not written: the release refuses the pin's places, so status has no count of this check"
	if got.Holds != nil || !strings.Contains(placeRows(got), why) {
		t.Errorf("the record is %+v; want none and the row %q\n%s", got.Holds, why, placeRows(got))
	}
}

// TestAToolNotComparedStillStopsTheRecord: a plugin that does not open, and a
// tool with both a row of the readers table and a plugin, leave a tool
// uncompared: no record is written.
//
// Risk: status counts a tool nothing compared as held.
// Planted: either line that keeps the rows of what was not compared taken out.
func TestAToolNotComparedStillStopsTheRecord(t *testing.T) {
	t.Parallel()
	const why = holdsName + " was not written: not every tool's plugin could be asked, so status has no count of this check"
	for name, set := range map[string]func(*porttest.StandinPlugin, *coreapi.ProjectAsk){
		"a plugin that does not open": func(p *porttest.StandinPlugin, _ *coreapi.ProjectAsk) { p.OpenErr = port.ErrNotApproved },
		"a row and a plugin": func(_ *porttest.StandinPlugin, a *coreapi.ProjectAsk) {
			a.Readers.Rows = []coreapi.Reader{{Tool: "lint-a", Files: []string{"b.json"}, Kind: "entries", Project: true}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := checkedWithPlace(t, "", set)
			if got.Holds != nil || !strings.Contains(placeRows(got), why) {
				t.Errorf("the record is %+v; want none and the row %q\n%s", got.Holds, why, placeRows(got))
			}
		})
	}
}

const holdsName = ".gragas/holds.json"

func placeRows(p model.ProjectCheck) string {
	out := ""
	for _, n := range p.NotChecked {
		out += n.Msg + "\n"
	}
	return out
}

// checkedWithPlace checks a project on a release whose rules fill from a place,
// with one plugin that extends a preset, and member put in the pin.
func checkedWithPlace(t *testing.T, member string, set ...func(*porttest.StandinPlugin, *coreapi.ProjectAsk)) model.ProjectCheck {
	t.Helper()
	return checkedWithPlaceOver(t, member, nil, set...)
}

// checkedWithPlaceOver is checkedWithPlace with the files of more in the project.
func checkedWithPlaceOver(t *testing.T, member string, more map[string]string, set ...func(*porttest.StandinPlugin, *coreapi.ProjectAsk)) model.ProjectCheck {
	t.Helper()
	return checkedWithDeny(t, member, more, map[string]any{"/deny/0": "views"}, set...)
}

// checkedWithDeny is checkedWithPlaceOver with the deny entry filled as fills
// says. A release a test writes carries no vocabulary, so an entry that fills
// a place cannot be completed there, and the release's preset is not compared.
func checkedWithDeny(t *testing.T, member string, more map[string]string, fills map[string]any, set ...func(*porttest.StandinPlugin, *coreapi.ProjectAsk)) model.ProjectCheck {
	t.Helper()
	ports, root, ask := projectWithDeny(t, "", member, more, fills, set...)
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// projectWithDeny is the project checkedWithDeny checks, with what a command
// over it takes. It lies in folder of its repository, "" for the root, and root
// is then that folder.
func projectWithDeny(t *testing.T, folder, member string, more map[string]string, fills map[string]any, set ...func(*porttest.StandinPlugin, *coreapi.ProjectAsk)) (port.Ports, model.Root, coreapi.ProjectAsk) {
	t.Helper()
	return projectWithBook(t, denyAt{folder: folder, member: member}, more, fills, func(*model.Book) {}, set...)
}

// denyAt is the folder a project lies in, what its pin names, and the files
// somebody edited after gragas placed them, by their new text.
type denyAt struct {
	folder, member string
	edited         map[string]string
}

// projectWithBook is projectWithDeny of a book that change has had its say in.
func projectWithBook(t *testing.T, at denyAt, more map[string]string, fills map[string]any, change func(*model.Book), set ...func(*porttest.StandinPlugin, *coreapi.ProjectAsk)) (port.Ports, model.Root, coreapi.ProjectAsk) {
	t.Helper()
	folder, member := at.folder, at.member
	const tool = "lint-a"
	book := followedBook(t)
	book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
	bound := model.Binding{Tool: tool, Target: "source", Key: "deny", Value: true,
		Severity: model.SeverityError, Rung: 1, RunPoint: "commit", Options: map[string]any{"deny": []any{nil}}, Fills: fills}
	for k := range book.Rules {
		book.Rules[k].Bindings = append(book.Rules[k].Bindings, bound)
	}
	change(&book)
	files, _ := parentRelease(bookText(t, book))
	files["presets/lint-a/standin.conf"] = "\n"
	w, root, f := projectInitWorldOf(t, files, "")
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the project was not set up: %+v", out)
	}
	held := heldFiles(t, w, root)
	held[".git"] = "gitdir: elsewhere\n"
	maps.Copy(held, more)
	// a file of more below .gragas/presets is one gragas placed
	for _, at := range slices.Backward(slices.Sorted(maps.Keys(more))) {
		if project.Placed(at) {
			held[lockPath] = strings.Replace(held[lockPath], `"tools":[`, `"tools":[{"digest":"`+digest.Prefixed([]byte(more[at]))+`","path":"`+at+`"},`, 1)
			held[lockPath] = strings.Replace(held[lockPath], `},]`, `}]`, 1)
		}
	}
	maps.Copy(held, at.edited)
	held[pinFile] = strings.Replace(held[pinFile], `"part:base"`, `"part:base","part:std"`, 1)
	held[pinFile] = strings.Replace(held[pinFile], `"source":`, member+`"source":`, 1)
	root = w.Seed("/proj", held)
	start := root
	if folder != "" {
		repo := map[string]string{".git": held[".git"]}
		for at, text := range held {
			if at != ".git" {
				repo[folder+"/"+at] = text
			}
		}
		root = w.Seed("/repo", repo)
		start = model.Root(string(root) + "/" + folder)
	}
	// a release a test writes carries no vocabulary unless its reader is given one
	if strings.Contains(fmt.Sprint(fills), "|imports") || slices.ContainsFunc(slices.Collect(maps.Keys(more)), project.Placed) {
		w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
			read, ok := bookIn(data)
			read.Vocabulary.Places = book.Vocabulary.Places
			return read, ok
		})
	}
	if module := more["go.mod"]; module != "" {
		w.SeedModule(root, "go.mod", module)
	}
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Files: coreapi.ProjectNames{Lock: lockPath, Holds: holdsName},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}}
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "2.5.0"})
	w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	p := servedBy(w, root, "a-lint", "1.0.0", tool)
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Extends = true
	p.Facts.Targets = []plugin.Target{plugin.TargetSource}
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"a.json"}, Beside: []string{}}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "deny", On: true}}}, nil
	}
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	ask.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	ask.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal,
		Clock: ports.Clock, Dependencies: ports.Dependencies, Root: root, Command: "check", Engine: "v0.0.0-test"}
	for _, f := range set {
		f(p, &ask)
	}
	return ports, start, ask
}

// TestCheckReadsTheModuleOfAPlaceFilledAsImports: check asks the project's own
// go.mod for the import path, and with none says so by the folder's name.
//
// Risk: the command hands no reader on, and every such rule is refused.
func TestCheckReadsTheModuleOfAPlaceFilledAsImports(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ module, want string }{
		"no module named": {"", "no go.mod at or above ui names its module"},
		"a module named":  {"example.com/mine", ""},
	} {
		module, want := c.module, c.want
		// the harness has a go.mod's text name its module
		got := checkedWithDeny(t, `"places":{"views":["ui/**"]},`, map[string]string{"go.mod": module}, map[string]any{"/deny/0": "views|imports"},
			func(p *porttest.StandinPlugin, _ *coreapi.ProjectAsk) { p.Facts.Extends = false })
		rows := placeRows(got)
		if strings.Contains(rows, "no module is read here") || !strings.Contains(rows, want) || want == "" && strings.Contains(rows, "go.mod") {
			t.Errorf("%s: %s", name, rows)
		}
	}
}
