package coreapi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// seedsBookQueries answers what the fake store answers of no book.
func seedsBookQueries(w *porttest.World) {
	// a query of the agent index finds no row
	seed := porttest.StoreSeed{Selects: map[string]model.StoreRows{}, Others: func(string) model.StoreRows { return model.StoreRows{} }}
	for _, q := range []string{
		"SELECT matcher_id, tag_id, matcher_kind, pattern, name FROM tag_matchers ORDER BY matcher_id",
		"SELECT dimension_id, when_missing FROM dimensions ORDER BY dimension_id",
		"SELECT dimension_id, tag_id FROM tags ORDER BY tag_id",
		"SELECT other_rulebook FROM rulebook_extends UNION ALL SELECT other_rulebook FROM rulebook_imports ORDER BY 1",
	} {
		seed.Selects[q] = model.StoreRows{}
	}
	w.SeedStore(seed)
}

// answersLoaded is the rule answers of the store loaded last.
func answersLoaded(t *testing.T, w *porttest.World) string {
	t.Helper()
	loads := w.StoreLoaded()
	if len(loads) > 0 {
		for _, f := range loads[len(loads)-1].Files {
			if f.Name == "rule_answers.jsonl" {
				return string(f.Data)
			}
		}
	}
	t.Fatal("no answers were loaded")
	return ""
}

// Risk: the agent files are written from the pin as it is, name a rule the pin
// the same plan writes leaves out, and the next check calls them stale.
func TestTheSkipsAnsweredForAreLeftOutOfTheAgentFilesBuild(t *testing.T) {
	t.Parallel()
	const rule = "std.errors.1"
	answers := func(pin string, added []model.Skip) string {
		t.Helper()
		u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", files: map[string]string{pinFile: pin, "go.mod": "module demo\n\ngo 1.26\n", "a.go": "package demo\n"}}
		w := upWorld(t, u)
		w.SeedRepo(rootOf(t, w), porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Files: u.files}}})
		fetchedInto(t, w, porttest.TreeSum(u.release(t, "1.0.0")))
		seedsBookQueries(w)
		book := []model.StoreFile{{Name: format.RulebookFile, Data: []byte(u.release(t, "1.0.0")[format.RulebookFile])}}
		if err := coreapi.AgentsBuiltWith(t.Context(), w.Ports(), upRepo, book, added); err != nil {
			t.Fatal(err)
		}
		return answersLoaded(t, w)
	}
	base := strings.Replace(upPin("1.0.0"), "part:base", "part:std", 1)
	skipped := strings.Replace(base, "{", `{"skip":[{"rule":"`+rule+`","reason":"r"}],`, 1)
	asked, written := answers(base, []model.Skip{{Rule: rule, Reason: "r"}}), answers(skipped, nil)
	if asked != written || asked == answers(base, nil) {
		t.Errorf("the files are built from\n%s\nand a check of the written pin judges\n%s", asked, written)
	}
}

// TestALineKeptAtUpgradeIsLeftOutOfTheAgentFilesItWrites: in a project opted
// in to a harness, a weaker line kept at upgrade is applied, and the agent
// files are built from what a check of the written project judges: the rule
// the pin now skips is left out of both.
//
// Risk: the upgrade writes the skip into the pin and agent files that still
// name the rule, and the next check calls them stale.
func TestALineKeptAtUpgradeIsLeftOutOfTheAgentFilesItWrites(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", places: map[string]string{"1.1.0": placedText}, spoil: mergesOwn()}
	u.ask = func(a *coreapi.ProjectAsk) { a.Files.Manifest = ".gragas/manifest.json" }
	u.ships = func(files map[string]string) {
		files["plugins/fixture/1.0.0/plugin.json"], files["plugins/fixture/1.0.0/plugin.wasm"] = string(harnessManifest("fixture", "1.0.0")), string(listWasm())
	}
	old := u.release(t, "1.0.0")
	u.files = map[string]string{upLock: upLockOf("1.0.0", porttest.TreeSum(old), old), ownAt: ownThree, "go.mod": "module demo\n\ngo 1.26\n"}
	optedInto(t)(u.files)
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		comparingBound(w, rootOf(t, w))
		approvesShipped(w, u.release(t, "1.1.0"))
		seedsBookQueries(w)
		// the agent index reads the shipped queries
		assets := realContractSchemas(t)
		shipped, err := filepath.Glob("../../host/assets/queries/*.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range shipped {
			data, err := os.ReadFile(at)
			if err != nil {
				t.Fatal(err)
			}
			assets["queries/"+filepath.Base(at)] = string(data)
		}
		w.SeedAssets(assets)
	}
	w := upWorld(t, u)
	w.SeedRepo(rootOf(t, w), porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Files: u.files}}})
	ch, refusal, err := upgradeIn(t, w, u)
	if err != nil || refusal != nil {
		t.Fatalf("upgrade: %v, %+v", err, refusal)
	}
	open := asksAfterThePlan(t, ch)
	if len(open) != 1 {
		t.Fatalf("asked about %+v, want the weaker line", open)
	}
	if err := ch.Keep(open[0], "", "r", ""); err != nil {
		t.Fatal(err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("outcome = %+v", out)
	}
	written := answersLoaded(t, w)
	pin, _ := w.File(rootOf(t, w), pinFile)
	if !strings.Contains(pin, `"base.errors.9"`) {
		t.Fatalf("the pin holds no skip:\n%s", pin)
	}
	book := []model.StoreFile{{Name: format.RulebookFile, Data: []byte(u.release(t, "1.1.0")[format.RulebookFile])}}
	if err := coreapi.AgentsBuiltWith(t.Context(), w.Ports(), upRepo, book, nil); err != nil {
		t.Fatal(err)
	}
	if judged := answersLoaded(t, w); judged != written {
		t.Errorf("the upgrade built the agent files from\n%s\nand a check of the written project judges\n%s", written, judged)
	}
}
