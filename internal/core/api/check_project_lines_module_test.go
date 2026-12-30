package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestCheckNamesTheImportAProgramConfigLost: a config that is a program, has
// findings and no longer names what its line imports gets one finding that says
// the lines and where each goes. Risk: findings of rules off with nothing
// saying why, or that finding where the import is there.
func TestCheckNamesTheImportAProgramConfigLost(t *testing.T) {
	t.Parallel()
	const target = "./.gragas/presets/standin/standin.conf"
	const imported = "import\tgragas\tfrom\t\"" + target + "\";\n"
	for name, c := range map[string]struct {
		config string
		want   int
		// says is what the finding holds, the two lines where it is nil
		says []string
	}{
		"the import is gone":               {config: "a off\n", want: 1},
		"the import is commented":          {config: "//import\"" + target + "\"\na off\n", want: 1},
		"the import is there":              {config: "import\"" + target + "\"\na off\n"},
		"the import is in a block comment": {config: "/*\n" + imported + "*/\na off\n", want: 1},
		"the import is not spread":         {config: imported + "a off\n", want: 1, says: []string{"does not use gragas", "add ...gragas,"}},
		"the spread is commented":          {config: imported + "/*...gragas,*/\n//...gragas,\na off\n", want: 1, says: []string{"add ...gragas,"}},
		"another name is not spread":       {config: "const\tours\t=\trequire(\"" + target + "\");\na off\n", want: 1, says: []string{"add ...ours,"}},
		"the import is spread":             {config: imported + "...gragas,\na off\n"},
		"the import is used unspread":      {config: imported + "extends:[gragas],\na off\n"},
		"a glob is no comment":             {config: "files:[\"**/*.ts\"],\n" + imported + "...gragas,\n/*end*/\na off\n"},
		"a template holds the name":        {config: imported + "message:`use,gragas`,\na off\n"},
		"a slash hides what follows":       {config: imported + "n:2/1,\na off\n"},
		"a slash and the import is gone":   {config: "n:2/1,\na off\n", want: 1},
		"the name is used in a template":   {config: imported + "message:`${gragas}`,\na off\n"},
		"a regex holds a backtick":         {config: imported + "ignores:[/`/],\n...gragas,\na off\n"},
		"a regex holds a comment's opener": {config: imported + "ignores:[/[/*]/],\n...gragas,\na off\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			project := buildsAs(nil, func(got plugin.BuildResponse) (plugin.BuildResponse, error) {
				got.Lines = []plugin.AddLine{{File: "standin.yml", Form: plugin.LineFormModule, Target: target}}
				return got, nil
			})
			project.manifest = append(project.manifest, ownConfig()...)
			// with no placed file the tool is read from its own config, where a
			// must rule of it is off
			project.gone, project.own = true, ""
			project.files = map[string]string{"standin.yml": c.config}
			project.bundle = bindsStandin
			project.wrap = func(_ *port.Ports, a *coreapi.ProjectAsk) {
				a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "standin", Files: []string{"standin.yml"}, Kind: "entries"})
			}
			got, _, err := project.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var said []model.GateFinding
			for _, f := range got.Findings {
				if f.Kind == model.GateWiringMissing && f.File == "standin.yml" {
					said = append(said, f)
				}
			}
			if len(said) != c.want {
				t.Fatalf("findings of the line = %+v, want %d; all %+v, not checked %+v", said, c.want, got.Findings, got.NotChecked)
			}
			for _, f := range said {
				says := c.says
				if says == nil {
					says = []string{`import gragas from "` + target + `";`, "...gragas,"}
				}
				for _, part := range append(says, "standin.yml") {
					if !strings.Contains(f.Msg, part) {
						t.Errorf("the finding says %q, want %q in it", f.Msg, part)
					}
				}
			}
		})
	}
}

// bindsStandin adds a rule of the part go that standin holds.
func bindsStandin(book string) string {
	const rules = `"rules": [`
	return strings.Replace(book, rules, rules+`{"id": "go.errors.9", "statement": "Hold it.", "strength": "must", "status": "active",
		"reasoning": {}, "origin": "authored", "scope": {"parts": ["go"]},
		"bindings": [{"tool": "standin", "target": "source", "key": "a", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1)
}
