package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// rootedRelease is a release whose plugin lets its built file stand at the
// root, where the tool takes it by itself.
func rootedRelease() placedProject {
	return placedProject{
		own: "d on\n",
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := readsPlaced(w, root)
			p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureRootFile)
			p.Facts.RootFile = new("standin.conf")
			return p
		},
		manifest: []string{
			`"needs": []`, `"needs": ["root-file"]`,
			`"warning": false, `, `"warning": false, "root_file": "standin.conf", "config": {"files": ["standin.conf"], "beside": ["package.json"]}, `,
		},
	}
}

// TestCheckHoldsTheFileAtTheRootAsAPlacedFile: a root file the lock holds is
// checked against the build and is no config of the project's own, and one
// nobody placed there is. Risk: the yes init took turns every later check red,
// or the root copy drifts from the build and check says nothing.
func TestCheckHoldsTheFileAtTheRootAsAPlacedFile(t *testing.T) {
	t.Parallel()
	const right = presetKeys + "d on\n"
	for name, row := range map[string]struct {
		rooted, held string
		says         string // "" for nothing against the root file
	}{
		"as built":          {rooted: right, held: right},
		"changed":           {rooted: right + "e on\n", held: right, says: "standin.conf"},
		"gone":              {held: right, says: "the placed file standin.conf is gone"},
		"the project's own": {rooted: right, says: "runs without"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := rootedRelease()
			c.rooted, c.rootHeld = row.rooted, row.held
			got, _, err := c.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var against []string
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "standin.conf") && !strings.Contains(f.Msg, ".gragas/presets") {
					against = append(against, f.Msg)
				}
			}
			switch {
			case row.says == "" && len(against) != 0:
				t.Errorf("findings against the root file: %q, want none", against)
			case row.says != "" && !strings.Contains(strings.Join(against, "\n"), row.says):
				t.Errorf("findings %+v, want one holding %q", got.Findings, row.says)
			}
		})
	}
}

// TestTheFileAtTheRootIsNotHandedOverAsTheProjectsOwn: where a plugin builds
// nothing of the project's in, check compares its configs as the project's
// own, and the root file it placed is none of them. Risk: gragas's lines are
// listed as the project's.
func TestTheFileAtTheRootIsNotHandedOverAsTheProjectsOwn(t *testing.T) {
	t.Parallel()
	c, handed := rootedRelease(), []string(nil)
	c.rooted, c.rootHeld = presetKeys, presetKeys
	c.files = map[string]string{"standin.yml": "e on\n"}
	c.manifest = append(ownConfig(), `"needs": []`, `"needs": ["root-file"]`,
		`"files": ["standin.yml"], `, `"files": ["standin.conf", "standin.yml"], `,
		`"warning": false, `, `"warning": false, "root_file": "standin.conf", `,
		`, "own": "project.json"`, "", `"provides": ["entries", "build"]`, `"provides": ["entries", "build", "compare"]`)
	install := c.install
	c.install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := install(w, root)
		p.Facts.Build.Own = nil
		compare := p.OnCompare
		p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			for _, f := range in.Own {
				handed = append(handed, string(f.Path))
			}
			return compare(in)
		}
		return p
	}
	if _, _, err := c.check(t); err != nil {
		t.Fatal(err)
	}
	if want := []string{"standin.yml"}; !slices.Equal(handed, want) {
		t.Errorf("compare was handed %q as own, want %q", handed, want)
	}
}
