package coreapi

import (
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheMustRulesNotKnownToRunInCIAreCounted: a must rule whose tool CI is
// not known to run is counted once, whatever left it so. Risk: a rule that
// nothing holds reads as held, because no number says otherwise.
func TestTheMustRulesNotKnownToRunInCIAreCounted(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	line := "{tool} run"
	held := map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line}}}
	noCommand := map[string]plugin.Tool{"lint": {}}
	rule := func(id string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Strength: model.Must, Status: model.Active}
	}
	lint := []audit.Binding{{Rule: "a.b.1", Tool: "lint"}}
	both := append([]audit.Binding{{Rule: "a.b.1", Tool: "other"}}, lint...)
	noPlugin := []model.NotChecked{{Tool: "gone", Left: &model.RulesLeft{Rules: []model.RuleID{"a.b.1"}, MustRules: []model.RuleID{"a.b.1"}}}}
	otherParts := []model.NotChecked{{Tool: "gone", Left: &model.RulesLeft{MustRules: []model.RuleID{"a.b.1"}, OtherParts: true}}}
	for name, c := range map[string]struct {
		run       string // the workflow's one step, "" for no workflow
		inPlay    []audit.Binding
		manifests map[string]plugin.Tool
		rows      []model.NotChecked
		waived    bool
		want      int
	}{
		"held":                      {run: "lint run", inPlay: lint, manifests: held},
		"no workflow, no plugin":    {inPlay: lint, want: 1},
		"not for these parts":       {run: "true", inPlay: lint, manifests: noCommand, rows: otherParts},
		"no workflow":               {inPlay: lint, manifests: held, want: 1},
		"cannot be told":            {run: "task lint", inPlay: lint, manifests: held, want: 1},
		"no approved plugin":        {run: "true", inPlay: lint, want: 1},
		"a plugin with no command":  {run: "true", inPlay: lint, manifests: noCommand, want: 1},
		"two cases, one rule":       {run: "true", inPlay: both, manifests: noCommand, want: 1},
		"no plugin in the release":  {run: "true", inPlay: lint, manifests: noCommand, rows: noPlugin},
		"waived":                    {run: "true", inPlay: lint, manifests: noCommand, waived: true},
		"a missing step, a finding": {run: "true", inPlay: lint, manifests: held},
	} {
		repo := fstest.MapFS{"Taskfile.yml": {Data: []byte("tasks:\n  lint:\n    cmds: [lint run]\n")}}
		if c.run != "" {
			repo[flow] = &fstest.MapFile{Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + c.run + "\n")}
		}
		h := atBase{head: repo, base: repo}
		in := wiredProject{repo: repo, ask: ProjectAsk{
			Readers:     Readers{Words: ShippedWords()},
			Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
			BaseRef:     "main",
			OpenHistory: func() (port.History, error) { return h, nil },
		}}
		look := ciTools{
			book: model.Book{Rules: []model.Rule{rule("a.b.1")}}, inPlay: c.inPlay, manifests: c.manifests,
			waived: func(string) (string, bool) { return "", c.waived }, today: "2026-12-24",
		}
		got := look.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{NotChecked: c.rows})
		if got.MustNotInCI != c.want {
			t.Errorf("%s: %d must rules not known to run in CI, want %d: %+v", name, got.MustNotInCI, c.want, got)
		}
	}
}
