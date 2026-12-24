package coreapi_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestStatusAndExplainSayARuleTheProjectsOwnCheckHolds: what check tells of
// the checks file, explain of the rule and of a path, and status, tell too.
// Planted failure: one of them drops the rows, and the rule reads as held by
// nothing.
func TestStatusAndExplainSayARuleTheProjectsOwnCheckHolds(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, script string
		state        model.HeldState
	}{
		{"wired", "make errors\n", model.HeldIsWired},
		{"not wired", "echo\n", model.HeldIsMissing},
	} {
		e := explainWorld(t, map[string]string{
			checksFile:        `{"checks":[{"command":"make errors","rule":"` + untooled + `","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n",
			".husky/pre-push": c.script,
		})
		e.ask.Files.Checks = checksFile
		want := []model.HeldState{c.state}
		states := func(rows []model.HeldRow) []model.HeldState {
			var out []model.HeldState
			for _, r := range rows {
				out = append(out, r.State)
			}
			return out
		}

		got, err := e.explain(t, "", untooled)
		if err != nil || got.Says == nil {
			t.Fatalf("%s: explain of the rule = %+v, %v", c.name, got, err)
		}
		if !slices.Equal(states(got.Says.ProjectChecks), want) {
			t.Errorf("%s: the rule's checks = %+v, want %v", c.name, got.Says.ProjectChecks, want)
		}

		got, err = e.explain(t, "", "a/x.go")
		if err != nil {
			t.Fatalf("%s: explain of a path: %v", c.name, err)
		}
		i := slices.IndexFunc(got.Rules, func(r model.PathRule) bool { return r.Rule == untooled })
		if i < 0 || !slices.Equal(states(got.Rules[i].ProjectChecks), want) {
			t.Errorf("%s: the path's rules = %+v, want %s with %v", c.name, got.Rules, untooled, want)
		}

		status, err := coreapi.StatusAt(t.Context(), e.Ports(), path.Join(string(e.root)), ".gragas/pin.json",
			coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Readers: e.ask.Readers, Releases: e.ask.Releases, Contracts: e.Ports().Schema})
		if err != nil {
			t.Fatalf("%s: status: %v", c.name, err)
		}
		if !slices.Equal(states(status.ProjectChecks), want) {
			t.Errorf("%s: status checks = %+v, want %v", c.name, status.ProjectChecks, want)
		}
	}
}

// TestStatusAndExplainSayAnEntryForATierRuleHasNoEffect: an entry for a rule
// the tier contract holds is no-effect in status and explain, as it is in
// check, and counts in a tree the contract is not in play in.
// Planted failure: one of them asks without the tier table and says wired.
func TestStatusAndExplainSayAnEntryForATierRuleHasNoEffect(t *testing.T) {
	t.Parallel()
	table, err := embedded(t).Ports().Assets.Read(coreapi.TiersFile)
	if err != nil {
		t.Fatal(err)
	}
	systems, err := embedded(t).Ports().Assets.Read(coreapi.SystemsTableFile)
	if err != nil {
		t.Fatal(err)
	}
	w := porttest.NewWorld(t)
	w.SeedAssets(map[string]string{coreapi.SystemsTableFile: string(systems),
		coreapi.TiersFile: strings.ReplaceAll(string(table), "gates.command.1", untooled)})
	tiers := coreapi.LoadTiers(w.Ports().Assets)
	if tiers.Refused != "" {
		t.Fatalf("the tier table is refused: %s", tiers.Refused)
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  model.HeldState
	}{
		"in play":     {map[string]string{"go.mod": "module example.org/p\n"}, model.HeldIsNoEffect},
		"not in play": {map[string]string{}, model.HeldIsWired},
	} {
		c.files[checksFile] = `{"checks":[{"command":"make errors","rule":"` + untooled + `","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
		c.files[".husky/pre-push"] = "make errors\n"
		e := explainWorld(t, c.files)
		e.ask.Files.Checks, e.ask.Tiers = checksFile, tiers

		got, err := e.explain(t, "", untooled)
		if err != nil || got.Says == nil {
			t.Fatalf("%s: explain of the rule = %+v, %v", name, got, err)
		}
		if rows := got.Says.ProjectChecks; len(rows) != 1 || rows[0].State != c.want {
			t.Errorf("%s: explain's checks = %+v, want one that is %s", name, rows, c.want)
		}

		status, err := coreapi.StatusAt(t.Context(), e.Ports(), path.Join(string(e.root)), ".gragas/pin.json",
			coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Readers: e.ask.Readers, Tiers: e.ask.Tiers, Releases: e.ask.Releases, Contracts: e.Ports().Schema})
		if err != nil {
			t.Fatalf("%s: status: %v", name, err)
		}
		if rows := status.ProjectChecks; len(rows) != 1 || rows[0].State != c.want {
			t.Errorf("%s: status's checks = %+v, want one that is %s", name, rows, c.want)
		}
	}
}
