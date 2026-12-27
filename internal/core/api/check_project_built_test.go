package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckBuildsAgainWithoutTheProjectsOwnFile: check counts, of a built
// file, only the rows the build does not write without the project's own.
// Risk: the second build is never asked, or is asked with the own file, and a
// row of gragas's is the project's debt.
func TestCheckBuildsAgainWithoutTheProjectsOwnFile(t *testing.T) {
	t.Parallel()
	const theirs, mine = "gragas-row\n", "gragas-row\nown-row\n"
	var builds []bool
	c := placedProject{own: "d on\n", have: mine, files: map[string]string{placedAt: mine},
		// one rule of the part go binds the counts
		bundle: func(book string) string {
			const was = `"id": "std.errors.1"`
			before, after, found := strings.Cut(book, was)
			if !found {
				t.Fatal("the stand-in bundle holds no " + was)
			}
			return before + `"id": "go.errors.1"` + strings.Replace(after, `"bindings": [`,
				`"bindings": [{"tool": "gragas", "key": "directive", "value": true, "severity": "error", "rung": 0, "run_point": "commit"},`, 1)
		},
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
			}
			p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
				builds = append(builds, len(in.Own) > 0)
				if len(in.Own) == 0 {
					return builtConf(theirs), nil
				}
				return builtConf(mine), nil
			}
			w.SeedRepo(root, porttest.Repo{Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{".gragas/pin.json": "{}"}}},
				Index: map[string]string{placedAt: mine}})
			return p
		},
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
			a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "standin", Files: []string{"standin.conf"}, Ignores: []string{"standin.conf"}})
		},
	}
	got, _, err := c.check(t)
	if err != nil {
		t.Fatal(err)
	}
	said := strings.Join(strings.Fields(placedSaid(got)), " ")
	for _, f := range got.Findings {
		said += " " + f.Msg
	}
	if len(builds) != 2 || !builds[0] || builds[1] {
		t.Errorf("the builds were asked with the own file: %v, want once with and once without", builds)
	}
	if !strings.Contains(said, "(1 against 0 at the merge base)") {
		t.Errorf("check says %q, want one row counted: the project's, not gragas's", said)
	}
}
