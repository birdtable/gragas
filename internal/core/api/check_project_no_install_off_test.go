package coreapi_test

import (
	"context"
	"errors"
	"io/fs"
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

// tracksAll is a history whose index holds every file of the work tree, the
// files gone, which are not there, and a submodule at module where it has one.
type tracksAll struct {
	port.History
	tree   port.Tree
	gone   []string
	module string
}

func (tracksAll) Base(context.Context, model.Root, string, string) (string, error) {
	return "", port.ErrNoBase
}

func (h tracksAll) Files(_ context.Context, root model.Root, _ string) ([]model.Entry, error) {
	repo, err := h.tree.FS(root)
	if err != nil {
		return nil, err
	}
	var out []model.Entry
	err = fs.WalkDir(repo, ".", func(file string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && file != ".git" {
			out = append(out, model.Entry{Path: file})
		}
		return err
	})
	for _, file := range h.gone {
		out = append(out, model.Entry{Path: file})
	}
	if h.module != "" {
		out = append(out, model.Entry{Path: h.module, Submodule: true})
	}
	return out, err
}

// TestAToolWithNothingOnOwesNoInstallWhereCIStartsNoneOfIt: with --ci and
// nothing installed, a tool whose run line starts a file of the build passes
// where gragas counted nothing of it on, no CI file starts that file and no file
// git tracks names it or its package, but for the lock, which always does. It fails where one
// does, or may: gragas cannot read the file or follow the call, or has no whole
// list of the files. It fails too where the build was refused, and where another
// such tool has an entry on.
//
// Risk: a job starts a file that nothing held to the lock, after a check that
// passed. Planted, each red in its rows: startsNone that says yes to every tool
// that is off, or does not ask off, each part of nowhere left out, noting that
// keeps nothing, CICallsUnread that finds nothing, one tool that is free freeing
// every other, mayName that is not asked, and each part of it left out.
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
	inSub := job("      - run: gragas check --ci\n        working-directory: sub\n")
	const left = `{"rule": "go.errors.1","reason":"r"}`
	for name, c := range map[string]struct {
		with    func(string) string
		skips   string
		files   map[string]string
		refused bool // the build is, or was not asked for
		other   bool // the release ships such a tool beside standin
		release map[string]string
		ask     func(*coreapi.ProjectAsk)
		// what git tracks beside every file of the project: files that are not
		// there, and a submodule; unlisted says that its list cannot be had
		tracks   []string
		module   string
		unlisted bool
		links    map[string]string
		folder   string // the folder of the repository the project lies in
		owed     bool
	}{
		"every entry off":                                                                   {with: switchedOff, files: clean},
		"every rule left out":                                                               {with: asItIs, skips: left, files: clean},
		"no CI file that gragas knows":                                                      {with: switchedOff, owed: true},
		"the line stands safely in CI":                                                      {with: switchedOff, files: map[string]string{flow: strings.Replace(job("      - run: gragas check --ci\n      - run: "+filledLine("")+"\n"), "      - uses: actions/checkout@v4\n", "", 1)}, owed: true},
		"a workflow that is no mapping and names the file":                                  {with: switchedOff, files: and(clean, ".github/workflows/b.yml", "- "+filledLine("")+"\n"), owed: true},
		"a call whose file a variable gives":                                                {with: switchedOff, files: ci("      - run: sh \"$FILE\"\n"), owed: true},
		"the line is still in CI":                                                           {with: switchedOff, files: ci("      - run: " + filledLine("") + "\n"), owed: true},
		"left out, the line still in CI":                                                    {with: asItIs, skips: left, files: ci("      - run: " + filledLine("") + "\n"), owed: true},
		"a script of CI starts the file":                                                    {with: switchedOff, files: and(ci("      - run: sh ci.sh\n"), "ci.sh", filledLine("")+"\n"), owed: true},
		"a workflow that is no mapping":                                                     {with: switchedOff, files: and(clean, ".github/workflows/b.yml", "- a\n"), owed: true},
		"a workflow past the read cap":                                                      {with: switchedOff, files: and(clean, ".github/workflows/b.yml", strings.Repeat("a\n", 5<<20)), owed: true},
		"a script past the read cap":                                                        {with: switchedOff, files: and(ci("      - run: make a\n"), "Makefile", strings.Repeat("a\n", 5<<20)), owed: true},
		"a job that calls another workflow":                                                 {with: switchedOff, files: and(clean, ".github/workflows/b.yml", "on: [push]\njobs:\n  b:\n    uses: some/where/.github/workflows/x.yml@v1\n"), owed: true},
		"an action of the project's own":                                                    {with: switchedOff, files: ci("      - uses: ./.github/actions/a\n"), owed: true},
		"a CI file of another kind":                                                         {with: switchedOff, files: and(clean, ".gitlab-ci.yml", "a:\n  script: [make]\n"), owed: true},
		"the build is refused":                                                              {with: switchedOff, files: clean, refused: true, owed: true},
		"another such tool has an entry on":                                                 {with: func(book string) string { return besideStandin(switchedOff(book)) }, files: clean, other: true, owed: true},
		"another such tool that none binds":                                                 {with: switchedOff, files: clean, other: true},
		"a table the release does not list":                                                 {with: switchedOff, files: clean, release: map[string]string{"checkers.jsonl": "-"}, owed: true},
		"a shipped manifest that is not read":                                               {with: switchedOff, files: clean, release: map[string]string{"plugins/standin/0.9.0/plugin.json": "{}\n", "plugins/standin/0.9.0/" + pluginbundle.ModuleFile: "module"}, refused: true, owed: true},
		"no table of CI files":                                                              {with: switchedOff, files: clean, ask: func(a *coreapi.ProjectAsk) { a.Tiers = coreapi.TierTable{} }, owed: true},
		"a hook manager runs the file":                                                      {with: switchedOff, files: and(ci("      - run: pre-commit run --all-files\n"), ".pre-commit-config.yaml", "repos:\n- repo: local\n  hooks:\n  - id: a\n    entry: "+filledLine("")+"\n"), owed: true},
		"another hook manager runs it":                                                      {with: switchedOff, files: and(ci("      - run: npx lefthook run pre-push\n"), "lefthook.yml", "pre-push:\n  commands:\n    a:\n      run: "+filledLine("")+"\n"), owed: true},
		"a task runner gragas does not read runs it":                                        {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    "+filledLine("")+"\n"), owed: true},
		"a program that starts a script that runs it":                                       {with: switchedOff, files: map[string]string{flow: ci("      - run: node tools/a.js\n")[flow], "tools/a.js": "require('child_process').execSync('sh ci.sh')\n", "ci.sh": filledLine("") + "\n"}, owed: true},
		"an action of another repository runs a script":                                     {with: switchedOff, files: and(ci("      - uses: some/retry@v3\n        with:\n          command: sh ci.sh\n"), "ci.sh", filledLine("")+"\n"), owed: true},
		"an action of another repository runs a target":                                     {with: switchedOff, files: and(ci("      - uses: some/retry@v3\n        with:\n          command: make lint\n"), "Makefile", "lint:\n\t"+filledLine("")+"\n"), owed: true},
		"a shorter path after a change of folder":                                           {with: switchedOff, files: ci("      - run: cd node_modules/@example && runner rulebook/checks/start.x\n"), owed: true},
		"the file is started with no ending":                                                {with: switchedOff, files: ci("      - run: runner node_modules/@example/rulebook/checks/start\n"), owed: true},
		"the file is started with no ending, in a justfile":                                 {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    runner node_modules/@example/rulebook/checks/start\n"), owed: true},
		"the file is started by a glob":                                                     {with: switchedOff, files: ci("      - run: runner node_modules/@example/rulebook/checks/*.x\n"), owed: true},
		"the file is started by a glob, in a justfile":                                      {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    runner node_modules/@example/rulebook/checks/*.x\n"), owed: true},
		"the file is started by a glob after a change of folder":                            {with: switchedOff, files: ci("      - run: cd node_modules/@example/rulebook/checks && runner *.x\n"), owed: true},
		"the file is started by a glob after a change of folder, in a justfile":             {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    cd node_modules/@example/rulebook/checks && runner *.x\n"), owed: true},
		"the file is started by a glob after a change to the scope's folder":                {with: switchedOff, files: ci("      - run: cd node_modules/@example && runner rulebook/checks/*.x\n"), owed: true},
		"the file is started by a glob after a change to the scope's folder, in a justfile": {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    cd node_modules/@example && runner rulebook/checks/*.x\n"), owed: true},
		"the file is started by a glob in a path with \\":                                   {with: switchedOff, files: ci("      - run: runner node_modules\\@example\\rulebook\\checks\\*.x\n"), owed: true},
		"the file is started by a glob in a path with \\, in a justfile":                    {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    runner node_modules\\@example\\rulebook\\checks\\*.x\n"), owed: true},
		"the file is started by its folder":                                                 {with: switchedOff, files: ci("      - run: runner node_modules/@example/rulebook/checks\n"), owed: true},
		"the file is started by its folder, in a justfile":                                  {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    runner node_modules/@example/rulebook/checks\n"), owed: true},
		"the file is started by a loop over the folder":                                     {with: switchedOff, files: ci("      - run: for f in node_modules/@example/rulebook/checks/*; do runner $f; done\n"), owed: true},
		"the file is started by a loop over the folder, in a justfile":                      {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    for f in node_modules/@example/rulebook/checks/*; do runner $f; done\n"), owed: true},
		"the file is started by its package":                                                {with: switchedOff, files: ci("      - run: npx @example/rulebook\n"), owed: true},
		"the file is started by its package, in a justfile":                                 {with: switchedOff, files: and(ci("      - run: just lint\n"), "justfile", "lint:\n    npx @example/rulebook\n"), owed: true},
		"the file is started by a search for its name":                                      {with: switchedOff, files: ci("      - run: find . -name start.x -exec runner {} +\n"), owed: true},
		"package.json asks for the package":                                                 {with: switchedOff, files: and(clean, "package.json", `{"devDependencies": {"@example/rulebook": "1.0.0"}}`+"\n"), owed: true},
		"package.json asks for another package of the scope":                                {with: switchedOff, files: and(clean, "package.json", `{"devDependencies": {"@example/icons": "1.0.0"}}`+"\n")},
		"a file past the read cap that no call names":                                       {with: switchedOff, files: and(clean, "data.txt", strings.Repeat("a\n", 5<<20)), owed: true},
		"a tracked file that is not there":                                                  {with: switchedOff, files: clean, tracks: []string{"gone.sh"}, owed: true},
		"a submodule, whose files git does not list":                                        {with: switchedOff, files: clean, module: "sub", owed: true},
		"a link, which gragas does not read":                                                {with: switchedOff, files: clean, links: map[string]string{"b.json": "a.json"}, owed: true},
		"no list of the files git tracks":                                                   {with: switchedOff, files: clean, unlisted: true, owed: true},
		"another file below .gragas names it":                                               {with: switchedOff, files: and(clean, ".gragas/ci.sh", filledLine("")+"\n"), owed: true},
		"a project in a folder, every entry off":                                            {with: switchedOff, folder: "sub", files: map[string]string{"../" + flow: inSub}},
		"a file above the project's folder names it":                                        {with: switchedOff, folder: "sub", files: map[string]string{"../" + flow: inSub, "../justfile": "lint:\n    " + filledLine("") + "\n"}, owed: true},
		"no words to read a shell by":                                                       {with: switchedOff, files: clean, ask: func(a *coreapi.ProjectAsk) { a.Readers.Words = coreapi.Readers{}.Words }, owed: true},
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
			p.folder, p.links = c.folder, c.links
			p.wrap = func(ports *port.Ports, a *coreapi.ProjectAsk) {
				a.Tiers, a.NeedInstall = coreapi.LoadTiers(embedded(t).Ports().Assets), true
				a.OpenHistory = func() (port.History, error) {
					if c.unlisted {
						return nil, errors.New("no history")
					}
					return tracksAll{tree: ports.Tree, gone: c.tracks, module: c.module}, nil
				}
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
			// the stand-in has no reader, which ends the run by a row of its own
			if !c.owed && slices.ContainsFunc(got.Findings, model.GateFinding.Fails) {
				t.Errorf("a finding fails, want none: %+v", got.Findings)
			}
		})
	}
}
