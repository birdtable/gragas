package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// overABaseWorld is the prove world of a rulebook with no rule of its own on
// a release of proveBook, whose go.errors.1 it changes from true to false,
// and what reads that release.
func overABaseWorld(t *testing.T) (proveWorld, coreapi.Releases) {
	t.Helper()
	return overABaseMarked(t, false, false)
}

// overABaseMarked is overABaseWorld with the base, the rulebook or both
// saying they are private.
func overABaseMarked(t *testing.T, privateBase, private bool) (proveWorld, coreapi.Releases) {
	t.Helper()
	base := proveBookValue()
	base.Identity.Name, base.Identity.Version = "company", "0.9.0"
	base.Identity.Private = privateBase
	released := porttest.BookFiles(base)
	released["pairs/go.errors.1/1/good.go"] = "package x\n"
	released["pairs/go.errors.1/1/bad.go"] = "package x // bad\n"
	own := proveBookValue()
	own.Rules = nil
	own.Identity.Private = private
	files := map[string]string{}
	for name, text := range porttest.BookFiles(own) {
		files["book/"+name] = text
	}
	files["book/rulebook.json"] = strings.Replace(files["book/rulebook.json"], "{", `{"base":{"name":"company","version":"0.9.0","source":"`+
		fixtureParent+`","fingerprint":"`+porttest.TreeSum(released)+`"},"change":[{"rule":"go.errors.1","value":false,"reason":"the wrapper does it"}],`, 1)
	pw := proveWorldOver(t, "lint-a", "1.0.0", maps.Clone(files))
	pw.w.Seed(releasesCache, nil)
	pw.w.SeedRelease(fixtureParent, parentTag, released)
	return pw, coreapi.Releases{Cache: releasesCache, Fetch: true, Contracts: pw.ports.Schema}
}

// TestProveReadsARulebookOverItsBaseAndSaysTheValueItHeldAt: prove of a
// rulebook on a base runs the base's example of the base's rule at the value
// the rulebook gives it, and at the base's where it does not hold there.
// Risk: the base is not read, or its value is not there to fall back to.
func TestProveReadsARulebookOverItsBaseAndSaysTheValueItHeldAt(t *testing.T) {
	t.Parallel()
	pw, releases := overABaseWorld(t)
	pw.steps.bads = []string{"", atBaseFinding}
	ask := proveAsk(pw.root, true)
	ask.Releases = releases
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || len(got.Cells) != 1 {
		t.Fatalf("got %+v, want the base's one case passed", got)
	}
	if len(got.AtBase) != 1 || !strings.HasPrefix(got.AtBase[0], "go.errors.1: ") || !strings.HasSuffix(got.AtBase[0], ": true") {
		t.Errorf("said %q, want the base's value of go.errors.1", got.AtBase)
	}
}

// TestAReleaseOverABaseSaysTheValueARuleWasProvenAt: a release made after
// prove held a changed rule at its base's value says so in differences.json,
// beside the value the rule ships with.
// Risk: the release says the rule's examples held at the value it ships.
func TestAReleaseOverABaseSaysTheValueARuleWasProvenAt(t *testing.T) {
	t.Parallel()
	pw, releases := overABaseWorld(t)
	pw.steps.bads = []string{"", atBaseFinding}
	ask := proveAsk(pw.root, true)
	ask.Releases = releases
	if got, err := coreapi.Prove(t.Context(), pw.ports, ask); err != nil || got.Word != model.Done {
		t.Fatalf("prove: %+v, %v", got, err)
	}
	// a release reads the plugin's bundle against the lock, which prove did not
	pw.w.SeedBundles(string(pw.root), map[model.PluginRef]model.PluginBundle{{Name: "lint-a", Version: "1.0.0"}: {Locked: proveBundle, Read: proveBundle}})
	plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if len(plan.Refused) > 0 {
		t.Fatalf("refused: %+v", plan.Refused)
	}
	var differences string
	for _, f := range plan.Files {
		if f.Path == "differences.json" {
			differences = string(f.Data)
		}
	}
	flat := strings.Join(strings.Fields(differences), "")
	for _, want := range []string{`"rule":"go.errors.1"`, `"is":false`, `"proven_at":true`} {
		if !strings.Contains(flat, want) {
			t.Errorf("differences.json holds no %s:\n%s", want, differences)
		}
	}
}
