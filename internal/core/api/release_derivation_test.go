package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// nextRelease assembles the base fixture as a release after previous, the
// last release as it was assembled, at version, with the files of change in place of
// the base fixture's.
func nextRelease(t *testing.T, previous *model.Bundle, version string, change map[string]string) (model.Bundle, error) {
	t.Helper()
	golden := fixtureFacts(t)
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/terms.schema.json",
		"v3/sources.schema.json", "v3/decisions.schema.json", "v3/exclusions.schema.json", "v3/history.schema.json",
		"v3/block.schema.json", "v3/checker.schema.json",
		"v3/rulemap.schema.json", "v3/document-grid.schema.json")
	assets := map[string]string{"release/actions.json": actionsTable(t)}
	for name, body := range filesBelow(t, bundleSchemas) {
		assets[contract.SchemaDir+"/v3/"+name] = body
	}
	w.SeedAssets(assets)
	p := w.Ports()
	files := filesBelow(t, fixtureBase)
	files[proof.Path] = fixtureGrid(t, golden)
	maps.Copy(files, change)
	root := w.Seed("repo", files)
	w.SeedRepo(root, porttest.Repo{})
	return coreapi.AssembleBundle(t.Context(), p, coreapi.BundleAsk{
		Root:      root,
		Engine:    string(golden.Versions.Engine),
		Release:   model.BundleRelease{Version: version, Date: string(golden.Release.Date)},
		Released:  true,
		Contracts: p.Schema,
		Derive:    true,
		Previous:  previous,
		Toward:    fixtureToward(golden),
	})
}

// TestTheBumpAndChangelogAreDerivedFromTheLastRelease: the fixture, assembled
// as release 1.2.0 and given as the last release, makes the same book a patch,
// 1.2.1, which is not refused. The same book at 1.2.0 or 1.3.0 is refused: its
// version is not the bump's. Control: the first release, with no last release,
// is a major bump.
func TestTheBumpAndChangelogAreDerivedFromTheLastRelease(t *testing.T) {
	t.Parallel()
	first, err := nextRelease(t, nil, "1.2.0", nil)
	if err != nil || !first.Derived || first.Bump != "major" || len(first.Changelog.Entries) == 0 {
		t.Fatalf("control: the first release is derived %v, bump %q, %d entries, note %q, error %v; want a major bump and an added entry for each rule", first.Derived, first.Bump, len(first.Changelog.Entries), first.Changelog.Note, err)
	}
	for _, c := range []struct {
		name, version string
	}{{"the same version", "1.2.0"}, {"a minor no change makes", "1.3.0"}} {
		b, err := nextRelease(t, &first, c.version, nil)
		if err != nil || !b.Derived {
			t.Fatalf("%s: assembled %v, derived %v; want it assembled and derived", c.name, err, b.Derived)
		}
		if !hasRefusal(b, "release "+c.version, "which is") {
			t.Errorf("%s: refusals %v; want release %s refused as no bump of the last", c.name, b.Refusals, c.version)
		}
	}
	patch, err := nextRelease(t, &first, "1.2.1", nil)
	if err != nil || len(patch.Refusals) != 0 {
		t.Errorf("control: the patch an unchanged book makes: refusals %v, error %v; want none", patch.Refusals, err)
	}
}

func hasRefusal(b model.Bundle, subject, why string) bool {
	for _, r := range b.Refusals {
		if r.Subject == subject && strings.Contains(r.Why, why) {
			return true
		}
	}
	return false
}
