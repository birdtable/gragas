package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAModuleBelowThatNoCommandRunsTheToolInIsSaid: a stand-in tool that says it
// needs a Go module, in a project whose root has one and a folder below has
// another. Where that module holds a Go file of a unit the tool has a rule in,
// and no command is found that runs the tool over it, check says so in a row,
// or that it is not known. Planted: no row written (the rows wanted red).
func TestAModuleBelowThatNoCommandRunsTheToolInIsSaid(t *testing.T) {
	t.Parallel()
	script := func(line string) string { return `{"scripts": {"lint": "` + line + `"}}` }
	ci := func(steps string) string {
		return "on: push\njobs:\n  gate:\n    runs-on: x\n    steps:\n" + steps
	}
	const workflow = ".github/workflows/ci.yml"
	none := func(dir string) string { return "no command was found that runs standin in " + dir }
	unknown := "it is not known whether a command runs standin in sub"
	below := map[string]string{"sub/go.mod": "module p/sub\n", "sub/pkg/x.go": "package pkg\n"}
	uses := "go 1.27\n\nuse (\n\t.\n\t./sub // below\n)\n"
	doc := twoStandinRules(t)
	for name, c := range map[string]struct {
		files map[string]string // beside the root's module and the CI file
		none  bool              // the module in sub is left out
		steps string
		want  []string
	}{
		"the root's line alone":    {want: []string{none("sub")}},
		"a module with no Go file": {none: true, files: map[string]string{"tools/go.mod": "module p/tools\n"}},
		"folders that ./... passes over": {none: true, files: map[string]string{
			"testdata/m/go.mod": "module m\n", "testdata/m/x.go": "package m\n",
			"vendor/m/go.mod": "module m\n", "vendor/m/x.go": "package m\n",
			".x/go.mod": "module x\n", ".x/x.go": "package x\n",
			"_y/go.mod": "module y\n", "_y/x.go": "package y\n",
		}},
		"another project's folder": {none: true, files: map[string]string{
			"n/.gragas/pin.json": nestedPin, "n/m/go.mod": "module m\n", "n/m/x.go": "package m\n",
		}},
		"a step that starts in it":           {steps: "      - working-directory: sub\n        run: standin run\n"},
		"a script that changes to it":        {files: map[string]string{"package.json": script("cd sub && standin run ./...")}},
		"a command that changes to it":       {steps: "      - run: cd sub && standin run\n"},
		"named, and go.work uses it":         {files: map[string]string{"go.work": uses}, steps: "      - run: standin run ./sub/...\n"},
		"named with no go.work":              {steps: "      - run: standin run ./sub/...\n", want: []string{none("sub")}},
		"named, and go.work does not use it": {files: map[string]string{"go.work": "go 1.27\n\nuse .\n"}, steps: "      - run: standin run ./sub/...\n", want: []string{none("sub")}},
		"a part of it named":                 {files: map[string]string{"go.work": uses}, steps: "      - run: standin run ./sub/pkg/...\n", want: []string{none("sub")}},
		"a part of it from inside":           {steps: "      - working-directory: sub\n        run: standin run ./pkg/...\n", want: []string{none("sub")}},
		"a config is no package":             {steps: "      - working-directory: sub\n        run: standin run --config ./x.yml\n"},
		"run by its version":                 {steps: "      - run: cd sub && go run example.invalid/cmd/standin@v2.15.0 run\n"},
		"run from a folder go changes to":    {steps: "      - run: go -C sub run example.invalid/cmd/standin@v2.15.0 run\n", want: []string{unknown}},
		"the same with the flag joined":      {steps: "      - run: go -C=sub run example.invalid/cmd/standin@v2.15.0 run\n", want: []string{unknown}},
		"another of the program's words":     {steps: "      - run: cd sub && standin mod download\n", want: []string{none("sub")}},
		"asked its version":                  {steps: "      - run: cd sub && standin --version\n", want: []string{none("sub")}},
		"a run continued on a line":          {steps: "      - run: |\n          cd sub && standin \\\n            run\n"},
		"installed by its version":           {steps: "      - run: cd sub && go install example.invalid/cmd/standin@v2.15.0\n", want: []string{none("sub")}},
		"a flag's value or a package":        {steps: "      - run: cd sub && standin run --out.path ./lint.json\n", want: []string{unknown}},
		"a file it is redirected to":         {steps: "      - run: cd sub && standin run 2> ./lint.log\n"},
		"a folder that varies":               {steps: "      - working-directory: ${{ matrix.dir }}\n        run: standin run\n", want: []string{unknown}},
		"a package that varies":              {steps: "      - run: standin run ./$DIR/...\n", want: []string{unknown}},
		"an action that runs it":             {steps: "      - uses: x/standin-action@v1\n        with:\n          working-directory: sub\n", want: []string{unknown}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var world *porttest.World
			files := map[string]string{
				"standin.yml": "a on\n", "x.go": "package p\n", "go.mod": "module p\n",
				workflow: ci("      - run: standin run\n" + c.steps),
			}
			if !c.none {
				maps.Copy(files, below)
			}
			maps.Copy(files, c.files)
			got, _, err := (placedProject{
				held: presetKeys, files: files,
				manifest: []string{
					`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"], "beside": ["package.json"]}, "wiring": {"run_line": "standin run", "go_module": true}, `,
					`"needs": []`, `"needs": ["entry-except", "go-module"]`,
				},
				bundle: func(string) string { return bookText(t, doc) },
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					world = w
					s := excepting(w, root)
					w.SeedRepo(root, porttest.Repo{Index: files, Bases: noBases()})
					yes, line := true, "standin run"
					s.Facts.Wiring = &plugin.Wiring{RunLine: &line, GoModule: &yes}
					return s
				},
				wrap: func(ports *port.Ports, a *coreapi.ProjectAsk) {
					readsScratch(ports, a)
					a.OpenHistory = func() (port.History, error) { return world.Ports().History, nil }
					a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
					a.Files.Manifest = ".gragas/manifest.json"
				},
			}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, "runs standin in ") {
					said = append(said, n.Msg)
				}
			}
			if !slices.Equal(said, c.want) {
				t.Errorf("rows %q, want %q; all %+v", said, c.want, got.NotChecked)
			}
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "runs standin in ") {
					t.Errorf("a finding: %q", f.Msg)
				}
			}
		})
	}
}
