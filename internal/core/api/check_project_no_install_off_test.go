package coreapi_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// besideStandin binds the tool other too, with an entry on, in the rule of
// oneStandinRule.
func besideStandin(book string) string {
	return strings.Replace(book, `{"tool": "gragas", "key": "directive"`,
		`{"tool": "other", "key": "k", "target": "source", "severity": "error", "rung": 1, "run_point": "commit"},{"tool": "gragas", "key": "directive"`, 1)
}

// TestAToolWithNothingOnOwesNoInstallWhereCIStartsNoneOfIt: with --ci and
// nothing installed, a tool whose run line starts a file of the build passes
// where gragas counted nothing of it on and no CI file starts that file. It
// fails where one does, or may: gragas cannot read the file or follow the call.
// It fails too where the build was refused, and where another such tool has an
// entry on.
//
// Risk: a job starts a file that nothing held to the lock, after a check that
// passed. Planted, each red in its rows: startsNone that says yes to every tool
// that is off, or does not ask off, each part of nowhere left out, noting that
// keeps nothing, CICallsUnread that finds nothing, and one tool that is free
// freeing every other.
func TestAToolWithNothingOnOwesNoInstallWhereCIStartsNoneOfIt(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	job := func(steps string) string {
		return "on: [push]\npermissions:\n  contents: read\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n" + steps
	}
	clean := map[string]string{flow: job("      - run: gragas check --ci\n")}
	ci := func(steps string) map[string]string { return map[string]string{flow: job(steps)} }
	and := func(files map[string]string, file, text string) map[string]string {
		return map[string]string{flow: files[flow], file: text}
	}
	const left = `{"rule": "go.errors.1"}`
	for name, c := range map[string]struct {
		with    func(string) string
		skips   string
		files   map[string]string
		refused bool // the build is, or was not asked for
		other   bool // the release ships such a tool beside standin
		release map[string]string
		ask     func(*coreapi.ProjectAsk)
		owed    bool
	}{
		"every entry off":                                  {with: switchedOff, files: clean},
		"every rule left out":                              {with: asItIs, skips: left, files: clean},
		"no CI file that gragas knows":                     {with: switchedOff, owed: true},
		"the line stands safely in CI":                     {with: switchedOff, files: map[string]string{flow: strings.Replace(job("      - run: gragas check --ci\n      - run: "+filledLine("")+"\n"), "      - uses: actions/checkout@v4\n", "", 1)}, owed: true},
		"a workflow that is no mapping and names the file": {with: switchedOff, files: and(clean, ".github/workflows/b.yml", "- "+filledLine("")+"\n"), owed: true},
		"a call whose file a variable gives":               {with: switchedOff, files: ci("      - run: sh \"$FILE\"\n"), owed: true},
		"the line is still in CI":                          {with: switchedOff, files: ci("      - run: " + filledLine("") + "\n"), owed: true},
		"left out, the line still in CI":                   {with: asItIs, skips: left, files: ci("      - run: " + filledLine("") + "\n"), owed: true},
		"a script of CI starts the file":                   {with: switchedOff, files: and(ci("      - run: sh ci.sh\n"), "ci.sh", filledLine("")+"\n"), owed: true},
		"a workflow that is no mapping":                    {with: switchedOff, files: and(clean, ".github/workflows/b.yml", "- a\n"), owed: true},
		"a workflow past the read cap":                     {with: switchedOff, files: and(clean, ".github/workflows/b.yml", strings.Repeat("a\n", 5<<20)), owed: true},
		"a script past the read cap":                       {with: switchedOff, files: and(ci("      - run: make a\n"), "Makefile", strings.Repeat("a\n", 5<<20)), owed: true},
		"a job that calls another workflow":                {with: switchedOff, files: and(clean, ".github/workflows/b.yml", "on: [push]\njobs:\n  b:\n    uses: some/where/.github/workflows/x.yml@v1\n"), owed: true},
		"an action of the project's own":                   {with: switchedOff, files: ci("      - uses: ./.github/actions/a\n"), owed: true},
		"a CI file of another kind":                        {with: switchedOff, files: and(clean, ".gitlab-ci.yml", "a:\n  script: [make]\n"), owed: true},
		"the build is refused":                             {with: switchedOff, files: clean, refused: true, owed: true},
		"another such tool has an entry on":                {with: func(book string) string { return besideStandin(switchedOff(book)) }, files: clean, other: true, owed: true},
		"another such tool that none binds":                {with: switchedOff, files: clean, other: true},
		"a table the release does not list":                {with: switchedOff, files: clean, release: map[string]string{"checkers.jsonl": "-"}, owed: true},
		"a shipped manifest that is not read":              {with: switchedOff, files: clean, release: map[string]string{"plugins/standin/0.9.0/plugin.json": "{}\n", "plugins/standin/0.9.0/" + pluginbundle.ModuleFile: "module"}, refused: true, owed: true},
		"no table of CI files":                             {with: switchedOff, files: clean, ask: func(a *coreapi.ProjectAsk) { a.Tiers = coreapi.TierTable{} }, owed: true},
		"no words to read a shell by":                      {with: switchedOff, files: clean, ask: func(a *coreapi.ProjectAsk) { a.Readers.Words = coreapi.Readers{}.Words }, owed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := nothingBuilt(t, c.with, c.skips)
			p.bare, p.gone, p.files = true, true, c.files
			p.release = map[string]string{"checkers.jsonl": "", "checks/start.x": "x\n", "package.json": `{"name":"@example/rulebook","version":"1.0.0"}` + "\n"}
			p.locked = []string{"checkers.jsonl", "checks/start.x"}
			if c.other {
				p.release["plugins/other/1.0.0/plugin.json"] = coreapi.TabledManifest("other")
				p.release["plugins/other/1.0.0/"+pluginbundle.ModuleFile] = "module"
				p.release["presets/other/standin.conf"] = placedText
			}
			maps.Copy(p.release, c.release)
			if p.release["checkers.jsonl"] == "-" {
				delete(p.release, "checkers.jsonl")
				p.locked = p.locked[1:]
			}
			p.wrap = func(_ *port.Ports, a *coreapi.ProjectAsk) {
				a.Tiers, a.NeedInstall = coreapi.LoadTiers(embedded(t).Ports().Assets), true
				a.OpenHistory = func() (port.History, error) { return nil, errors.New("no history") }
				if c.ask != nil {
					c.ask(a)
				}
			}
			install := runsBy(p.install, tabledLine)
			p.install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				s := install(w, root)
				if c.refused && c.release == nil {
					s.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
						return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "unnamed.json", Role: plugin.RoleShown, Text: "{}\n"}}}, nil
					}
				}
				return s
			}
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if said := everythingSaid(got); strings.Contains(said, "no file is placed for standin") == c.refused {
				t.Fatalf("standin built to no file: %t, want %t: %s", c.refused, !c.refused, said)
			}
			f := ofKind(got, model.GateNoBuildInstalled)
			if len(f) != 1 || f[0].Fails() != c.owed || (got.NotInstalled != nil) != c.owed {
				t.Errorf("found %+v and says %+v first, want one that fails: %t", f, got.NotInstalled, c.owed)
			}
			// the stand-in has no reader and no history, which end the run by rows of their own
			if !c.owed && slices.ContainsFunc(got.Findings, model.GateFinding.Fails) {
				t.Errorf("a finding fails, want none: %+v", got.Findings)
			}
		})
	}
}
