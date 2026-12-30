package coreapi_test

import (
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
		"every rule left out": {asItIs, `{"rule": "go.errors.1"}`, "the pin leaves out every rule of it that applies here"},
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
	}{"on": {"", true}, "left out": {`{"rule": "go.errors.1"}`, false}} {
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
