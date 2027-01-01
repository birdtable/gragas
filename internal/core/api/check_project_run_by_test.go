package coreapi_test

import (
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAConfigBelowThatNoCommandRunsIsSaid: a stand-in tool whose configs are a
// project's, with one at the project's top and one in the folder a, run by a
// command. Where the top's leaves out files of a, or may, and no command is
// found that runs the tool on a's config, check says so in a row. It says
// nothing where the top's takes them in or a command runs the tool there.
// Planted: no row written (the rows wanted red).
func TestAConfigBelowThatNoCommandRunsIsSaid(t *testing.T) {
	t.Parallel()
	const (
		none    = "no command was found that runs standin on a/standin.yml"
		maybe   = none + ", and it is not known whether the config at the project's top takes it in"
		unknown = "it is not known whether a command runs standin on a/standin.yml"
	)
	script := func(line string) string { return `{"scripts": {"types": "` + line + `"}}` }
	ci := func(steps string) string {
		return "on: push\njobs:\n  gate:\n    runs-on: x\n    steps:\n" + steps
	}
	const workflow = ".github/workflows/ci.yml"
	doc := twoStandinRules(t)
	for name, c := range map[string]struct {
		top   string
		files map[string]string
		want  string
		noTop bool
	}{
		"the top's leaves it out":            {top: "off a/**", want: none},
		"the top's may leave it out":         {top: "partial files", want: maybe},
		"the top's takes it in":              {top: ""},
		"the top's leaves out another":       {top: "off gen/**"},
		"run by -p":                          {top: "off a/**", files: map[string]string{"package.json": script("standin -p a/standin.yml")}},
		"run by --build":                     {top: "off a/**", files: map[string]string{"package.json": script("standin --build a")}},
		"run by the folder's script":         {top: "off a/**", files: map[string]string{"a/package.json": script("standin --noEmit")}},
		"run by a script that changes to it": {top: "off a/**", files: map[string]string{"package.json": script("cd a && standin")}},
		"run by a CI step in it":             {top: "off a/**", files: map[string]string{workflow: ci("      - working-directory: a\n        run: standin\n")}},
		"run by a CI step at the top alone":  {top: "off a/**", files: map[string]string{workflow: ci("      - working-directory: .\n        run: standin\n      - working-directory: a\n        run: make\n")}, want: none},
		"a step in a folder that varies":     {top: "off a/**", files: map[string]string{workflow: ci("      - working-directory: ${{ matrix.dir }}\n        run: standin\n")}, want: unknown},
		"a list after -b takes each":         {top: "off a/**", files: map[string]string{"package.json": script("standin -b gen a")}},
		"a build that names nothing":         {top: "off a/**", files: map[string]string{"package.json": script("standin -b")}, want: unknown},
		"no config at the top":               {want: none, noTop: true},
		"a cd after the tool ran":            {top: "off a/**", files: map[string]string{"package.json": script("standin && cd a && make")}, want: none},
		"a cd on a later line":               {top: "off a/**", files: map[string]string{workflow: ci("      - run: |\n          standin\n          cd a && make\n")}, want: none},
		"a folder set after its command":     {top: "off a/**", files: map[string]string{workflow: ci("      - run: standin\n        working-directory: a\n")}},
		"in parentheses":                     {top: "off a/**", files: map[string]string{"package.json": script("(cd a && standin)")}},
		"by -p in parentheses":               {top: "off a/**", files: map[string]string{"package.json": script("(cd a && standin -p .)")}},
		"parentheses closed before it":       {top: "off a/**", files: map[string]string{"package.json": script("(cd a && make) && standin")}, want: none},
		"the cd of another hook":             {top: "off a/**", files: map[string]string{"lefthook.yml": "pre-commit:\n  commands:\n    web:\n      run: cd a && make\n    types:\n      run: standin\n"}, want: none},
		"the cd of another task":             {top: "off a/**", files: map[string]string{"Taskfile.yml": "tasks:\n  web: cd a && make\n  types: standin\n"}, want: none},
		"run by npx with its version":        {top: "off a/**", files: map[string]string{"package.json": script("cd a && npx standin@5")}},
		"a task with a dir":                  {top: "off a/**", files: map[string]string{"Taskfile.yml": "tasks:\n  t:\n    dir: a\n    cmds:\n      - standin\n"}, want: unknown},
		"a hook with a root":                 {top: "off a/**", files: map[string]string{"lefthook.yml": "pre-commit:\n  commands:\n    t:\n      root: a\n      run: standin\n"}, want: unknown},
		"a cd in a list of GitLab's":         {top: "off a/**", files: map[string]string{".gitlab-ci.yml": "t:\n  script:\n    - cd a\n    - standin\n"}, want: unknown},
		"a config that varies":               {top: "off a/**", files: map[string]string{"package.json": script("standin -p $d")}, want: unknown},
		"a config of the matrix":             {top: "off a/**", files: map[string]string{workflow: ci("      - run: standin -p ${{ matrix.dir }}\n")}, want: unknown},
		"a build of the top's config":        {top: "off a/**", files: map[string]string{"package.json": script("standin -b standin.yml")}, want: unknown},
		"run in a package it picks":          {top: "off a/**", files: map[string]string{"package.json": script("pnpm --filter a exec standin")}, want: unknown},
		"a key of another type beside":       {top: "off a/**", files: map[string]string{"package.json": `{"husky": false, "scripts": {"t": "standin -p a/standin.yml"}}`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"standin.yml": "a on\n" + c.top + "\n", "a/standin.yml": "a on\n", "a/x.go": "package a\n", "gen/x.go": "package gen\n",
				"go.mod": "module p\n", "a/go.mod": "module p/a\n",
			}
			files["a/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [go]\n")
			maps.Copy(files, c.files)
			if c.noTop {
				delete(files, "standin.yml")
			}
			got := ranByProject(t, doc, "", files, "", nil)
			var said []string
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, "standin on a/standin.yml") {
					said = append(said, n.Msg)
				}
			}
			var want []string
			if c.want != "" {
				want = []string{c.want}
			}
			if !slices.Equal(said, want) {
				t.Errorf("rows %q, want %q; all %+v", said, want, got.NotChecked)
			}
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "standin on a/standin.yml") {
					t.Errorf("a finding: %q", f.Msg)
				}
			}
		})
	}
}

// ranByProject is check of a project in folder that holds files, whose stand-in
// tool's configs are the project's, its plugin giving each as the line that runs
// it on one package's config, "" for none.
func ranByProject(t *testing.T, doc model.Book, folder string, files map[string]string, each string, top map[string]string) model.ProjectCheck {
	t.Helper()
	var world *porttest.World
	got, _, err := (placedProject{
		folder: folder, top: top,
		held: presetKeys, files: files,
		manifest: []string{
			`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"], "beside": ["package.json"], "project": true}, "wiring": {"run_line": "node_modules/.bin/standin --noEmit"}, `,
			`"needs": []`, `"needs": ["entry-except"]`, `"extends": false`, `"extends": true`,
			`, "own": "project.json"`, "",
		},
		bundle: func(string) string { return bookText(t, doc) },
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			world = w
			s := excepting(w, root)
			held := maps.Clone(top)
			if held == nil {
				held = map[string]string{}
			}
			for at, text := range files {
				held[path.Join(folder, at)] = text
			}
			w.SeedRepo(root, porttest.Repo{Index: held, Bases: noBases()})
			projects, line := true, "node_modules/.bin/standin --noEmit"
			s.Facts.Extends, s.Facts.Config.Project = true, &projects
			s.Facts.Build.Own = nil
			s.Facts.Wiring = &plugin.Wiring{RunLine: &line}
			if each != "" {
				s.Facts.Wiring.RunLineConfig = &each
			}
			return s
		},
		wrap: func(ports *port.Ports, a *coreapi.ProjectAsk) {
			readsScratch(ports, a)
			a.OpenHistory = func() (port.History, error) { return world.Ports().History, nil }
			a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			a.Files.Manifest = ".gragas/manifest.json"
			a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
		},
	}).check(t)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestAPackagesPrintedLineIsItsConfigsRun: a plugin that gives a line for one
// package's config, and a CI that holds that line as init prints it, which
// counts as the run of the config. No other form does, and a plugin that gives
// no such line is judged as before: the row only ever goes.
// Planted: the line not asked for (the printed cases red).
func TestAPackagesPrintedLineIsItsConfigsRun(t *testing.T) {
	t.Parallel()
	const each, printed = "node_modules/.bin/{tool} --conf {config}", "node_modules/.bin/standin --conf a/standin.yml"
	ci := func(step string) string {
		return "on: push\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n      - " + step + "\n"
	}
	run := func(line string) string { return ci("run: " + line) }
	doc := twoStandinRules(t)
	for name, c := range map[string]struct {
		folder, each, workflow string
		said                   bool
	}{
		"the line as printed":                  {each: each, workflow: run(printed)},
		"the same, the plugin giving none":     {workflow: run(printed), said: true},
		"the program by its name alone":        {each: each, workflow: run("standin --conf a/standin.yml"), said: true},
		"the config written another way":       {each: each, workflow: run("node_modules/.bin/standin --conf ./a/standin.yml"), said: true},
		"a failure that is let pass":           {each: each, workflow: run(printed + " || true"), said: true},
		"the line echoed":                      {each: each, workflow: run("echo " + printed), said: true},
		"in a folder, from the folder":         {folder: "svc", each: each, workflow: ci("working-directory: svc\n        run: " + printed)},
		"in a folder, the line run at the top": {folder: "svc", each: each, workflow: run(printed), said: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"standin.yml": "a on\noff a/**\n", "a/standin.yml": "a on\n", "a/x.go": "package a\n", "go.mod": "module p\n",
				"a/go.mod": "module p/a\n", "a/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
			}
			top := map[string]string{".github/workflows/ci.yml": c.workflow}
			if c.folder == "" {
				maps.Copy(files, top)
				top = nil
			}
			got := ranByProject(t, doc, c.folder, files, c.each, top)
			row := "no command was found that runs standin on " + path.Join(c.folder, "a/standin.yml")
			said := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Msg == row })
			if said != c.said {
				t.Errorf("the row %q said %t, want %t", row, said, c.said)
			}
			// a row only ever goes: no finding comes with the member, and no row
			without := ranByProject(t, doc, c.folder, files, "", top)
			if !reflect.DeepEqual(got.Findings, without.Findings) {
				t.Errorf("findings %+v, and %+v without the member", got.Findings, without.Findings)
			}
			for _, n := range got.NotChecked {
				if !slices.ContainsFunc(without.NotChecked, func(w model.NotChecked) bool { return w.Msg == n.Msg }) {
					t.Errorf("a row the member added: %q", n.Msg)
				}
			}
		})
	}
}
