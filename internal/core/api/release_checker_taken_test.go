package coreapi_test

import (
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseShipsATakenCheckerAsItsParentReleasedIt: a row from the parent is
// planned with the files the parent released, and refused with one byte
// changed. Risk: a rulebook ships code of its own under its parent's proof.
func TestAReleaseShipsATakenCheckerAsItsParentReleasedIt(t *testing.T) {
	t.Parallel()
	check := bookCheck{name: "wrap-plugin", publisher: "team-a", text: "built\n"}
	tag := withChecks(t, upRelease(t, "0.9.0"), check)
	tag["checkers.jsonl"] = strings.Replace(tag["checkers.jsonl"], `"tool":"node"`, `"tool":"lint-a"`, 1)
	hash := porttest.TreeSum(tag)
	row := `{"name":"wrap-plugin","tool":"lint-a","publisher":"team-a","tests":"src.js","from":"` + parentSource + `"}` + "\n"
	for name, c := range map[string]struct{ given, says string }{
		"the parent's files": {check.text, ""},
		"one byte changed":   {"builT\n", "are not the ones"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newProveWorldServingOf(t, "lint-a", proveBookValue(checked, func(b *model.Book) {
				b.Identity.Tested.MinEngine = "0.13.0"
				b.Identity.Governance.CheckerPublishers = []string{"team-a"}
				b.Identity.Kind = model.KindOverlay
				b.Identity.Extends = &model.Extends{Rulebook: parentSource, Version: "0.9.0", Source: parentSource, ContentHash: model.Digest(hash)}
			}), map[string]string{"book/checkers.jsonl": row, "checkers/wrap-plugin/src.js": "source\n"})
			readStandIns(pw.w)
			pw.w.Seed(releasesCache, nil)
			pw.w.SeedRelease(parentSource, parentTag, tag)
			if _, err := release.Fetch(t.Context(), port.Readers{Medium: pw.ports.Medium, Remote: pw.ports.Remote}, pw.ports.Tree, releasesCache,
				release.Want{Source: parentSource, Version: "0.9.0", ContentHash: hash}, nil); err != nil {
				t.Fatalf("Fetch the parent: %v", err)
			}
			pw.w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json", "v3/document-changelog.schema.json")...)
			assets := map[string]string{"release/actions.json": actionsTable(t)}
			for file, body := range filesBelow(t, bundleSchemas) {
				assets[path.Join(contract.SchemaDir, "v3", file)] = body
			}
			pw.w.SeedAssets(assets)
			held := map[model.PluginRef]model.PluginBundle{}
			for _, plugin := range []string{"lint-a", "lint-b"} {
				held[model.PluginRef{Name: plugin, Version: "1.0.0"}] = model.PluginBundle{Locked: proveBundle, Read: proveBundle}
			}
			pw.w.SeedBundles(string(pw.root), held)
			checkersCommitted(t, pw.w, pw.root, porttest.Repo{})
			pw.w.Seed(builtCheckers, map[string]string{"wrap-plugin/index.js": c.given})
			pw.w.Seed(builtCheckers+"/wrap-plugin", map[string]string{"index.js": c.given})
			releases := coreapi.Releases{Cache: releasesCache, Contracts: pw.ports.Schema}
			got, err := coreapi.PlanRelease(t.Context(), pw.ports, checkersAsk(t, pw.root, releases))
			switch {
			case c.says == "" && err != nil:
				t.Fatalf("not planned: %v", err)
			case c.says == "" && len(got.Files) == 0:
				t.Fatalf("planned with no file, refused: %+v", got.Refused)
			case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
				t.Fatalf("got %v and %+v, want a refusal that says %q", err, got.Refused, c.says)
			}
		})
	}
}
