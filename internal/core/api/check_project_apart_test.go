package coreapi_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAProjectIsHeldToTheStatementOfTheRuleItFollows: react and server state
// max two ways, so the release holds neither. A project that follows one of
// them is held to that one, as the tool's plugin reads it; one that follows
// both can't have either, and never ends done.
//
// Risk: check ends done on a project whose config holds any value, or none.
func TestAProjectIsHeldToTheStatementOfTheRuleItFollows(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		parts, config string
		findings      int
		row           string
		word          model.Word
	}{
		"its own value":      {`"part:react"`, "max 3\n", 0, "", model.Done},
		"the other's value":  {`"part:react"`, "max 5\n", 1, "", model.Findings},
		"no entry":           {`"part:react"`, "other 1\n", 1, "", model.Findings},
		"the other rule":     {`"part:server"`, "max 5\n", 0, "", model.Done},
		"follows both rules": {`"part:react","part:server"`, "max 3\n", 0, "react.a.1, server.a.1", model.NotReady},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, extends := range []bool{false, true} {
				got := checkedApart(t, apartProject{c.parts, c.config, extends, model.Active, false, false, false, nil, false})
				if got.Word() != c.word {
					t.Errorf("the check ends %q, want %q\n%s", got.Word(), c.word, placeRows(got))
				}
				var found []string
				for _, f := range got.Findings {
					if strings.Contains(f.Msg, "max") {
						found = append(found, f.Msg)
					}
				}
				if len(found) != c.findings {
					t.Errorf("%d findings about max, want %d: %q\n%s", len(found), c.findings, found, placeRows(got))
				}
				named := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Tool == "lint-a" })
				if named != (c.row != "") || !strings.Contains(placeRows(got), c.row) {
					t.Errorf("the rows are %+v, want the clash's row: %v", got.NotChecked, c.row != "")
				}
			}
		})
	}
}

// TestAFolderThatFollowsOnlyTheTrialRuleIsHeldToIt: the release's preset has
// the active rule's value, and a project that follows the trial alone is right
// with the trial's.
//
// Risk: a right project has a finding for a rule it does not follow.
func TestAFolderThatFollowsOnlyTheTrialRuleIsHeldToIt(t *testing.T) {
	t.Parallel()
	for _, extends := range []bool{false, true} {
		got := checkedApart(t, apartProject{`"part:server"`, "max 5\n", extends, model.Trial, false, false, false, nil, false})
		var found []string
		for _, f := range got.Findings {
			if strings.Contains(f.Msg, "max") {
				found = append(found, f.Msg)
			}
		}
		if got.Word() != model.Done || len(found) != 0 {
			t.Errorf("extends %v: the check ends %q with %q\n%s", extends, got.Word(), found, placeRows(got))
		}
	}
}

// TestASideThatCannotBeBuiltLeavesAnExtendingToolUncompared: a tool that
// extends and places no file is compared by the names it builds, so those are
// what a side that fails takes out.
//
// Risk: a folder on that side is held to the release's preset, and nothing
// says so.
func TestASideThatCannotBeBuiltLeavesAnExtendingToolUncompared(t *testing.T) {
	t.Parallel()
	for _, placed := range []bool{false, true} {
		got := checkedApart(t, apartProject{`"part:server"`, "max 3\n", true, model.Trial, true, placed, false, nil, false})
		named := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "standin builds no 5") })
		if got.Word() != model.NotReady || !named {
			t.Errorf("the check ends %q, the build's error said %v\n%s", got.Word(), named, placeRows(got))
		}
	}
}

// placedConf is the placed file of apartProject, which is then its config.
const placedConf = ".gragas/presets/lint-a/a.json"

// apartProject is a project that follows parts and whose a.json is config, of a
// tool that extends a preset or not, where server's rule has the status server.
type apartProject struct {
	parts, config string
	extends       bool
	server        model.Status
	// sideFails has the tool refuse to build the side that holds server's rule.
	sideFails bool
	// placed has the project's config be a placed file, and the plugin say
	// which of them it holds: none.
	placed bool
	// second adds a server rule on another key, min, set to 2.
	second bool
	// more are further files of the project.
	more map[string]string
	// onlyApart leaves the release no entry but the key stated two ways.
	onlyApart bool
}

// checkedApart checks p on a release where react sets max to 3 and server to 5.
func checkedApart(t *testing.T, p apartProject) model.ProjectCheck {
	t.Helper()
	ports, root, ask := apartWorld(t, p, "", "")
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// apartAlso changes the release's book before it is written, and the installed plugin
// after it is set up. preset is added to the release's own preset file.
type apartAlso struct {
	book   func(*model.Book)
	preset string
	plugin func(*porttest.StandinPlugin)
}

// apartWorld is p set up on that release. change are the lines of the pin's
// change, and the tool's build leaves out a key it is given the value lost of.
func apartWorld(t *testing.T, p apartProject, change, lost string, also ...apartAlso) (port.Ports, model.Root, coreapi.ProjectAsk) {
	t.Helper()
	const tool = "lint-a"
	book := followedBook(t)
	book.Structure.Layers = append(book.Structure.Layers, model.Layer{Slug: "other", Name: "Other", Parts: []model.Part{
		{Slug: "react", Name: "React"}, {Slug: "server", Name: "Server"}}})
	book.Vocabulary.Tags = append(book.Vocabulary.Tags, model.VocabularyTag{ID: "other", Dimension: "layer"},
		model.VocabularyTag{ID: "react", Dimension: model.PartDimension, Implies: []string{"other"}},
		model.VocabularyTag{ID: "server", Dimension: model.PartDimension, Implies: []string{"other"}})
	was := book.Rules[0]
	book.Rules = nil
	for id, value := range map[string]int{"react.a.1": 3, "server.a.1": 5} {
		r := was
		r.ID, r.Status, r.Strength, r.Scope = model.RuleID(id), model.Active, model.Must, nil
		if id == "server.a.1" {
			r.Status = p.server
		}
		r.Bindings = []model.Binding{{Tool: tool, Target: "source", Key: "max", Value: json.Number(fmt.Sprint(value)),
			Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}}
		book.Rules = append(book.Rules, r)
	}
	if p.second {
		r := was
		r.ID, r.Status, r.Strength, r.Scope = "server.b.1", model.Active, model.Must, nil
		r.Bindings = []model.Binding{{Tool: tool, Target: "source", Key: "min", Value: json.Number("2"),
			Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}}
		book.Rules = append(book.Rules, r)
	}
	for _, a := range also {
		a.book(&book)
	}
	slices.SortFunc(book.Rules, func(a, b model.Rule) int { return strings.Compare(string(a.ID), string(b.ID)) })
	files, _ := parentRelease(bookText(t, book))
	files["presets/lint-a/standin.conf"] = "other 1\n"
	if p.second {
		files["presets/lint-a/standin.conf"] += "min 2\n"
	}
	if p.onlyApart {
		files["presets/lint-a/standin.conf"] = ""
	}
	for _, a := range also {
		files["presets/lint-a/standin.conf"] += a.preset
	}
	w, root, f := projectInitWorldOf(t, files, "")
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the project was not set up: %+v", out)
	}
	held := heldFiles(t, w, root)
	held[".git"] = "gitdir: elsewhere\n"
	held["a.json"] = p.config
	maps.Copy(held, p.more)
	held[pinFile] = strings.Replace(held[pinFile], `"part:base"`, `"part:base",`+p.parts, 1)
	if change != "" {
		held[pinFile] = strings.Replace(held[pinFile], `"tags":`, `"change":[`+change+`],"tags":`, 1)
	}
	if p.placed {
		const at = placedConf
		held[at] = p.config
		delete(held, "a.json")
		held[lockPath] = strings.Replace(held[lockPath], `"tools":[`, `"tools":[{"digest":"`+digest.Prefixed([]byte(held[at]))+`","path":"`+at+`"},`, 1)
		held[lockPath] = strings.Replace(held[lockPath], `},]`, `}]`, 1)
		w.ReadBooks(format.LoadQueries(), bookIn)
	}
	root = w.Seed("/proj", held)
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Files: coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, Manifest: ".gragas/manifest.json"},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}}
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "2.5.0"})
	w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	installed := readsApart(w, root, p, lost)
	for _, a := range also {
		a.plugin(installed)
	}
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	ask.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	ask.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal,
		Clock: ports.Clock, Root: root, Command: "check", Engine: "v0.0.0-test"}
	return ports, root, ask
}

// readsApart installs the plugin of lint-a that reads a.json by its lines and
// builds the release's preset with a line for each entry it is handed.
func readsApart(w *porttest.World, root model.Root, as apartProject, lost string) *porttest.StandinPlugin {
	const tool = "lint-a"
	p := servedBy(w, root, "a-lint", "1.0.0", tool)
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Extends = as.extends
	if as.placed {
		p.Facts.Needs = []string{plugin.FeaturePlacedHeld}
	}
	p.Facts.Targets = []plugin.Target{plugin.TargetSource}
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"a.json"}, Beside: []string{}}
	if as.placed {
		p.Facts.Config.Files = []string{placedConf}
	}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: []string{"standin.conf"}}
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		if len(in.Config) == 0 {
			return plugin.EntriesResponse{}, nil
		}
		return plugin.EntriesResponse{Entries: entriesIn(strings.ReplaceAll(*in.Config[0].Data.Text, " ", " on "))}, nil
	}
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		text := *in.Inputs[0].Data.Text
		for _, e := range in.Packages[0].Entries {
			if as.sideFails && fmt.Sprint(e.Value) == "5" {
				return plugin.BuildResponse{}, errors.New("standin builds no 5")
			}
			value := e.Value
			for _, row := range in.Changed {
				if row.Key == e.Key && len(row.Folders) == 0 {
					value = row.Value
				}
			}
			if lost != "" && fmt.Sprint(value) == lost {
				continue
			}
			text += fmt.Sprintf("%s %v\n", e.Key, value)
		}
		return builtConf(text), nil
	}
	return p
}
