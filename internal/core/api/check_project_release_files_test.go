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

// changedAfter is a tree whose file at, in the releases cache, has other bytes
// once the release's bundle was read: as one changed after the release was
// held to its fingerprint.
type changedAfter struct {
	port.Tree
	bundles *bundleReads
	at      string
}

func (c changedAfter) changed(root model.Root, at string) bool {
	return c.bundles.n > 0 && at == c.at && strings.HasPrefix(string(root), releasesCache)
}

func (c changedAfter) Read(root model.Root, at string) ([]byte, error) {
	if c.changed(root, at) {
		return []byte(`{"name":"other"}`), nil
	}
	return c.Tree.Read(root, at)
}

func (c changedAfter) ReadWithin(root model.Root, at string, limit int64, names port.Names) ([]byte, error) {
	if c.changed(root, at) {
		return []byte(`{"name":"other"}`), nil
	}
	return c.Tree.ReadWithin(root, at, limit, names)
}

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
			bundles := &bundleReads{}
			got, _, err := placedProject{
				release: map[string]string{"package.json": `{"name":"rulebook","version":"1.0.0"}`, shipped: "x\n"},
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := reads(w, root)
					from := "node_modules"
					p.Facts.ResolveFrom = &from
					p.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
					return p
				},
				wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
					bundles.Schema = p.Schema
					p.Schema = bundles
					p.Tree = changedAfter{p.Tree, bundles, c.at}
					a.Releases.Contracts = bundles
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
