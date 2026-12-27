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

// TestCheckHoldsEachFileItReadsOfTheReleaseToItsDigest: the manifest that
// names the installed package and a file the release ships for a counted tool
// are believed only with the digest the release's list gives.
//
// Risk: a file changed in the cache after the release was verified decides
// what the check holds. Planted: either read by path again says nothing.
func TestCheckHoldsEachFileItReadsOfTheReleaseToItsDigest(t *testing.T) {
	t.Parallel()
	const shipped = "presets/counted/counted.conf"
	for name, c := range map[string]struct{ at, says string }{
		"unchanged":                {},
		"the package's manifest":   {at: "package.json", says: "the package the release is published as: package.json changed after"},
		"a file the release ships": {at: shipped, says: "the files the release ships were not counted: " + shipped + " changed after"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var world *porttest.World
			got, _, err := placedProject{
				release: map[string]string{"package.json": `{"name":"rulebook","version":"1.0.0"}`, shipped: "x\n"},
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					world = w
					p := reads(w, root)
					p.Facts.Build = nil // a tool that builds is asked for no installed build
					from := "node_modules"
					p.Facts.ResolveFrom = &from
					p.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
					return p
				},
				wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
					// the file has other bytes once the release was walked
					p.Remote = &altered{Remote: p.Remote, w: world,
						picks: func(r model.Root) bool { return c.at != "" && strings.HasPrefix(string(r), releasesCache) },
						alter: func(files map[string]string) { files[c.at] = `{"name":"other"}` }}
					a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "counted", Files: []string{"counted.conf"}, Directive: "nolint"})
				},
			}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var rows []string
			for _, f := range got.Findings {
				rows = append(rows, f.Msg)
			}
			for _, n := range got.NotChecked {
				rows = append(rows, n.Msg)
			}
			said, want := strings.Join(rows, "\n"), c.says
			if want == "" { // unchanged: the build was looked for, and none is there
				want = "no installed build of release 1.0.0 was found"
			}
			if c.says == "" && strings.Contains(said, "changed after") || !strings.Contains(said, want) {
				t.Errorf("the check said %s\nwant %q", said, want)
			}
		})
	}
}
