package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// ofServices and switchedOff change the rule of oneStandinRule: its scope is
// services alone, or its binding of standin's key a is off.
func ofServices(book string) string {
	return strings.Replace(book, `"id": "go.errors.1"`, `"id": "go.errors.1", "scope": {"kinds": ["service"]}`, 1)
}

func switchedOff(book string) string {
	return strings.Replace(book, `"key": "a", "target": "source", "severity": "error"`,
		`"key": "a", "target": "source", "severity": "off"`, 1)
}

func asItIs(book string) string { return book }

// nothingBuilt is a command line project of oneStandinRule, changed by with,
// whose plugin answers no file to load.
func nothingBuilt(t *testing.T, with func(string) string, skips string) placedProject {
	t.Helper()
	one := oneStandinRule(t)
	return placedProject{
		skips: skips, tags: `,"kind:cli"`, bundle: func(book string) string { return with(one(book)) },
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.Facts.Build.Names = append(p.Facts.Build.Names, "shown.json")
			p.Facts.Needs = []string{plugin.FeatureOffEntries}
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
			}
			p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
				return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "shown.json", Role: plugin.RoleShown, Text: "{}\n"}}}, nil
			}
			return p
		},
	}
}

// runsBy is install with standin's run line, from a package in node_modules.
func runsBy(install func(*porttest.World, model.Root) *porttest.StandinPlugin, line string) func(*porttest.World, model.Root) *porttest.StandinPlugin {
	return func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		s := install(w, root)
		from := "node_modules"
		s.Facts.ResolveFrom, s.Facts.Wiring = &from, &plugin.Wiring{RunLine: &line}
		s.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
		return s
	}
}

func everythingSaid(p model.ProjectCheck) string {
	out := placedSaid(p)
	for _, f := range p.Findings {
		out += "\n" + f.Msg
	}
	for _, n := range p.NotChecked {
		out += "\n" + n.Msg
	}
	return out
}

// TestAToolWithNothingOnPlacesNoFile: with nothing on, a plugin that answers no
// file is taken at it, check asks for neither file nor line, and the plan says
// why. Planted failure: the plan is refused, "builds no standin.conf".
func TestAToolWithNothingOnPlacesNoFile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		with       func(string) string
		skips, why string
	}{
		"no entry":            {ofServices, "", "none of the release's rules for it applies here"},
		"every rule left out": {asItIs, `{"rule": "go.errors.1","reason":"r"}`, "the pin leaves out every rule of it that is given an entry here"},
		"every entry off":     {switchedOff, "", "every entry of it is off"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := nothingBuilt(t, c.with, c.skips)
			p.bare, p.gone = true, true
			// a config of the tool's own: there is no placed file for it to stand against
			p.manifest, p.files = ownConfig(), map[string]string{"standin.yml": "x\n"}
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := everythingSaid(got)
			if want := "no file is placed for standin: " + c.why; !strings.Contains(said, want) {
				t.Errorf("check does not say %q: %s", want, said)
			}
			for _, f := range got.Findings {
				if strings.Contains(f.File+f.Msg, "standin") {
					t.Errorf("a finding on the tool: %+v", f)
				}
			}
			if strings.Contains(said, "builds no") || strings.Contains(said, "take the lines") {
				t.Errorf("check says: %s", said)
			}
		})
	}
}

// TestARuleAtReportKeepsTheSecondFile: a tool whose rules are all at report has
// something on, so its second file is placed with no file to load beside it.
// Planted failure: it is dropped, "places none here".
func TestARuleAtReportKeepsTheSecondFile(t *testing.T) {
	t.Parallel()
	const shown = ".gragas/presets/standin/shown.json"
	for name, c := range map[string]struct {
		files map[string]string
		want  string // what is said of the file, "" for nothing
	}{
		"as placed": {map[string]string{shown: "{}\n"}, ""},
		"gone":      {nil, "is gone"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := nothingBuilt(t, asItIs, "")
			p.levels = `{"for":"all","is":"report"}`
			p.bare, p.gone, p.shownHeld, p.files = true, true, "{}\n", c.files
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, f := range got.Findings {
				if strings.HasSuffix(f.File, "shown.json") {
					said = append(said, f.Msg)
				}
			}
			if all := strings.Join(said, "\n"); (c.want == "") != (all == "") || !strings.Contains(all, c.want) {
				t.Errorf("of %s check says %q, want %q: %s", shown, all, c.want, everythingSaid(got))
			}
		})
	}
}

// TestAFileOfAToolWithNothingOnIsTakenAway: a file the lock holds from before is
// behind, and the lines that run the tool are asked out. Planted failure: the
// file is kept without a word.
func TestAFileOfAToolWithNothingOnIsTakenAway(t *testing.T) {
	t.Parallel()
	// a file of CI's that runs the tool without naming the file
	p := nothingBuilt(t, switchedOff, "")
	p.files = map[string]string{"lefthook.yml": "pre-commit:\n  commands:\n    a:\n      run: standin ./...\n"}
	p.wrap = func(_ *port.Ports, a *coreapi.ProjectAsk) { a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets) }
	got, _, err := p.check(t)
	if err != nil {
		t.Fatal(err)
	}
	said := everythingSaid(got)
	if strings.Contains(said, "standin.conf is named") {
		t.Errorf("check asks what names a file that goes: %s", said)
	}
	// the file is to go, so no command is asked to name it
	for _, f := range got.Findings {
		if strings.HasSuffix(f.File, "standin.conf") && !strings.Contains(f.Msg, "places none here") {
			t.Errorf("a finding on the file that goes: %+v", f)
		}
	}
	for _, want := range []string{"places none here, since nothing of its tool is on", "take it away",
		"take the lines that run standin out of CI and the hooks"} {
		if !strings.Contains(said, want) {
			t.Errorf("check does not say %q: %s", want, said)
		}
	}
}

// TestAToolWithSomethingOnStillOwesItsFile: one entry on and no file is the
// plugin's fault, as before. Planted failure: the file is dropped in silence.
func TestAToolWithSomethingOnStillOwesItsFile(t *testing.T) {
	t.Parallel()
	got, _, err := nothingBuilt(t, asItIs, "").check(t)
	if err != nil {
		t.Fatal(err)
	}
	if said := everythingSaid(got); !strings.Contains(said, "builds no standin.conf") {
		t.Errorf("check does not refuse the answer: %s", said)
	}
}

// TestInitPlacesNoFileAndAsksNoLineForAToolWithNothingOn: init's plan says it,
// writes no file for the tool, and asks for no line that runs it. Planted
// failure: the run line stays and stops in the project's CI.
func TestInitPlacesNoFileAndAsksNoLineForAToolWithNothingOn(t *testing.T) {
	t.Parallel()
	book := followedBook(t)
	rule := book.Rules[0]
	rule.ID, rule.Status, rule.Scope = "std.a.1", model.Active, nil
	rule.Bindings = []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "a"}}
	book.Rules = append(book.Rules, rule)
	tree := placingRelease(t)
	tree[format.RulebookFile] = releaseJSON(bookText(t, book))
	w, root, f := placingWorld(t, tree)
	p := joins(w, root)
	p.Facts.Build.Names = append(p.Facts.Build.Names, "shown.json")
	p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "shown.json", Role: plugin.RoleShown, Text: "{}\n"}}}, nil
	}
	change := newProjectInit(t, w, root, f, true)
	out := change.Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("outcome = %+v, %+v", out, out.Refusal)
	}
	if _, there := w.File(root, placedAt); there {
		t.Errorf("%s was written", placedAt)
	}
	said := placedLines(out.Plan)
	for _, s := range out.Plan.Sections {
		said += "\n" + strings.Join(s.Lines, "\n")
	}
	if want := "no file is placed for standin: none of the release's rules for it applies here"; !strings.Contains(said, want) {
		t.Errorf("the plan does not say %q: %s", want, said)
	}
	lines := change.OneWayIn(model.ProjectWiring{Lines: []model.WiringLine{
		{Kind: model.WiringHook, Tool: "standin", Text: "run it"},
		{Kind: model.WiringSetting, Tool: "standin", Text: "its setting"},
		{Kind: model.WiringHook, Tool: "other", Text: "another's"},
	}}).Lines
	if len(lines) != 1 || lines[0].Text != "another's" {
		t.Errorf("lines = %+v, want the other tool's alone", lines)
	}
}

// TestCheckAsksNoRunLineForAToolWithNothingOn: check asks for no line that runs
// the tool, where it asks for it with something on. Planted failure: the hook
// line is still demanded.
func TestCheckAsksNoRunLineForAToolWithNothingOn(t *testing.T) {
	t.Parallel()
	const runs = "standin ./..."
	for name, c := range map[string]struct {
		skips string
		asked bool
	}{"on": {"", true}, "left out": {`{"rule": "go.errors.1","reason":"r"}`, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := nothingBuilt(t, asItIs, c.skips)
			p.bare, p.gone = true, true
			p.manifest = []string{`"warning": false, `, `"warning": false, "wiring": {"run_line": "{tool} ./..."}, `}
			p.files = map[string]string{"lefthook.yml": "pre-commit: {}\n"}
			p.wrap = func(_ *port.Ports, a *coreapi.ProjectAsk) { a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets) }
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := everythingSaid(got)
			for _, f := range got.Findings {
				said += "\n" + f.Fix
			}
			if strings.Contains(said, runs) != c.asked {
				t.Errorf("check asks for %q: want %v: %+v", runs, c.asked, got.Findings)
			}
		})
	}
}

// TestCheckAsksNoCIStepForAToolWithNothingOn: CI is asked for no command of a
// tool whose file is not placed, every entry off or the rule left out by a skip
// with in. Planted failure: "no CI step runs" for it.
func TestCheckAsksNoCIStepForAToolWithNothingOn(t *testing.T) {
	t.Parallel()
	const flow = "on: [push]\npermissions:\n  contents: read\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo\n"
	for name, c := range map[string]struct {
		with  func(string) string
		skips string
	}{
		"every entry off": {switchedOff, ""},
		// the rule applies in the package a alone, a service
		"left out by folder": {ofServices, `{"rule": "go.errors.1", "in": ["a"],"reason":"r"}`},
	} {
		for kind, line := range map[string]string{"a plain line": "{tool} ./...", "a table line": tabledLine} {
			t.Run(name+", "+kind, func(t *testing.T) {
				t.Parallel()
				p := nothingBuilt(t, c.with, c.skips)
				p.bare, p.gone = true, true
				p.files = map[string]string{".github/workflows/ci.yml": flow, "a/a.json": "{}\n",
					".gragas/manifest.json":   jsonLine("format: 1\nparts: [go]\nkinds: [cli]\n"),
					"a/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\nkinds: [service]\n")}
				// the pin names both kinds, and the root's manifest narrows it to one
				p.tags = `,"kind:cli","kind:service"`
				// a table line is filled from these, or CI is asked no command of it
				p.release = map[string]string{"checkers.jsonl": "", "package.json": `{"name":"@example/rulebook","version":"1.0.0"}` + "\n"}
				p.wrap = func(_ *port.Ports, a *coreapi.ProjectAsk) {
					a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
					a.Files.Manifest = ".gragas/manifest.json"
					// the work tree is walked: the world's index holds no file
					a.OpenHistory = func() (port.History, error) { return nil, errors.New("no history") }
				}
				p.install = runsBy(p.install, line)
				got, _, err := p.check(t)
				if err != nil {
					t.Fatal(err)
				}
				if said := everythingSaid(got); !strings.Contains(said, "no file is placed for standin") {
					t.Fatalf("the tool was not built to no file: %s", said)
				}
				for _, f := range got.Findings {
					if f.Rule == "go.errors.1" || strings.Contains(f.Msg+f.Fix, "standin ") {
						t.Errorf("a finding on the tool: %+v", f)
					}
				}
			})
		}
	}
}

// TestARuleThatAppliesIsNotSaidNotTo: a rule that applies and is given no
// entry is said so, and nothing speaks of a placed file. Planted failure: "none
// of the release's rules for it applies here" beside the line that names one.
func TestARuleThatAppliesIsNotSaidNotTo(t *testing.T) {
	t.Parallel()
	p := nothingBuilt(t, ofServices, "")
	p.bare, p.gone, p.tags = true, true, ""
	got, _, err := p.check(t)
	if err != nil {
		t.Fatal(err)
	}
	said := everythingSaid(got)
	for _, want := range []string{"no file is placed for standin: no rule of it that applies here gives it an entry",
		"standin is not given go.errors.1, for a kind"} {
		if !strings.Contains(said, want) {
			t.Errorf("check does not say %q: %s", want, said)
		}
	}
	if strings.Contains(said, "the file placed for standin") {
		t.Errorf("check speaks of a file that is not placed: %s", said)
	}
}

// TestUpgradePlansNoRunLineForAToolWithNothingOn: an upgrade's plan prints no
// line for CI of a tool it builds to no file, nor of one whose first build waits for
// an approval. Planted failure: the line beside the words that ask it out.
func TestUpgradePlansNoRunLineForAToolWithNothingOn(t *testing.T) {
	t.Parallel()
	for want, approved := range map[string]bool{"no file is placed for " + tabledTool: true, "the lines that run it come then too": false} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			said := plannedWithNothingOn(t, approved)
			if !strings.Contains(said, want) {
				t.Fatalf("the plan does not say %q: %s", want, said)
			}
			if strings.Contains(said, "checks/start.x") {
				t.Errorf("the plan prints the run line: %s", said)
			}
		})
	}
}

// plannedWithNothingOn is what an upgrade's plan says of a release whose one tool
// has a {table} line and nothing on, with its plugin approved or not.
func plannedWithNothingOn(t *testing.T, approved bool) string {
	t.Helper()
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", ships: func(files map[string]string) {
		shipsPlugin(t, files, tabledTool, strings.ReplaceAll(tabledWiring, "standin", tabledTool),
			`"provides": ["entries"]`, `"provides": ["entries", "build"], "build": {"names": ["`+tabledTool+`.conf", "shown.json"], "inputs": ["`+tabledTool+`.conf"], "mark": false, "own": "project.json"}`)
		files["presets/"+tabledTool+"/"+tabledTool+".conf"], files["checkers.jsonl"] = placedText, ""
	}}
	u.files = map[string]string{pinFile: strings.Replace(strings.Replace(upPin("1.0.0"), "part:base", "part:std", 1),
		`"tags"`, `"skip": [{"rule": "std.errors.1","reason":"r"}, {"rule": "std.errors.4","reason":"r"}], "tags"`, 1)}
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		s := servedBy(w, rootOf(t, w), tabledTool, "1.0.0", tabledTool)
		own := "project.json"
		s.Facts.Build = &plugin.ManifestBuild{Names: []string{tabledTool + ".conf", "shown.json"}, Inputs: []string{tabledTool + ".conf"}, Own: &own}
		s.Facts.Provides = append(s.Facts.Provides, plugin.OpBuild)
		s.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "shown.json", Role: plugin.RoleShown, Text: "{}\n"}}}, nil
		}
		if approved {
			approvesShipped(w, u.release(t, "1.1.0"))
		}
	}
	_, plan, refused, err := upgraded(t, u)
	if refused != nil || err != nil {
		t.Fatalf("%+v, %v", refused, err)
	}
	said := placedLines(plan)
	for _, s := range plan.Sections {
		said += "\n" + strings.Join(s.Lines, "\n")
	}
	return said
}

// TestAHeldFileOfAToolWithNothingOnIsNotSaidDropped: the plan of preset and of
// upgrade says why a file from before goes. Planted failure: "the release
// places it no more", and the release does place it.
func TestAHeldFileOfAToolWithNothingOnIsNotSaidDropped(t *testing.T) {
	t.Parallel()
	install := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := joins(w, root)
		p.Facts.Build.Names = append(p.Facts.Build.Names, "shown.json")
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "shown.json", Role: plugin.RoleShown, Text: "{}\n"}}}, nil
		}
		return p
	}
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText},
		spoil: append(mergesOwn(), `"standin.conf"], "inputs"`, `"standin.conf", "shown.json"], "inputs"`)}
	u.files = map[string]string{upLock: presetHolds(t, u, placedText), placedAt: placedText}
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		approvesShipped(w, u.release(t, "1.0.0"))
	}
	w, root, _, change := presetIn(t, u)
	install(w, root)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	out, _ := ch.Preview(t.Context())
	said := placedLines(out.Plan)
	if !strings.Contains(said, "taken away: the release places none here, since nothing of standin is on") {
		t.Errorf("the plan: %s %+v", said, out.Refusal)
	}
}
