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
	for name, c := range map[string]struct {
		config string
		want   int
	}{
		"the import is gone":      {config: "a off\n", want: 1},
		"the import is commented": {config: "//import\"" + target + "\"\na off\n", want: 1},
		"the import is there":     {config: "import\"" + target + "\"\na off\n"},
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
				for _, part := range []string{`import gragas from "` + target + `";`, "...gragas,", "standin.yml"} {
					if !strings.Contains(f.Msg, part) {
						t.Errorf("the finding says %q, want %q in it", f.Msg, part)
					}
				}
			}
		})
	}
}
