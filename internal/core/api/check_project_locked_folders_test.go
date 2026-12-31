package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAPackagesOwnConfigThatLeavesALockedRuleOutFails: a package's linter file
// that turns a locked rule off fails as a way round it, a should rule too,
// whose missing line alone ends nothing.
//
// Risk: one package turns a locked rule off in its linter file and check passes.
func TestAPackagesOwnConfigThatLeavesALockedRuleOutFails(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lock bool
		off  string
		want []string
	}{
		"off in a package": {true, "a off\n", []string{"go.errors.9 is locked by the rulebook example, and packages/a/standin.yml leaves standin in packages/a, without it"}},
		"on in a package":  {true, "a on\n", nil},
		"not locked":       {false, "a off\n", nil},
	} {
		got, _, _ := folderProject{should: true, lock: c.lock, packages: []string{"packages/a"},
			files: map[string]string{"standin.yml": "a on\n", "packages/a/standin.yml": c.off}}.check(t)
		var said []string
		for _, f := range got.Findings {
			if f.Kind == model.GateLockedRule {
				if !f.Fails() || f.File != "packages/a/standin.yml" || !strings.Contains(f.Fix, "a line of allow") {
					t.Errorf("%s: %+v", name, f)
				}
				said = append(said, f.Msg)
			}
		}
		if !slices.Equal(said, c.want) {
			t.Errorf("%s: check says %q, want %q", name, said, c.want)
		}
	}
}

// TestALineThePluginCantJudgeIsNotHeldForALockedRule: a line that is not as
// built, with no word on which value is looser, fails a locked should rule as
// a way round it.
//
// Risk: a value the plugin can't rank loosens a locked rule and check passes.
func TestALineThePluginCantJudgeIsNotHeldForALockedRule(t *testing.T) {
	t.Parallel()
	no := false
	const unsure = "go.errors.9 is locked by the rulebook example, and standin.yml has a line for it that may be weaker, so it is not held"
	for name, c := range map[string]struct {
		lock   bool
		looser *bool
		want   []string
	}{
		"not ranked":          {true, nil, []string{unsure}},
		"not ranked, no lock": {false, nil, nil},
		"ranked as no looser": {true, &no, nil},
	} {
		got, _, _ := folderProject{should: true, lock: c.lock, files: map[string]string{"standin.yml": "a on\n"},
			answer: func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
				return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: in.Own[0].Path, Line: 1, EndLine: 1,
					Rule: "go.errors.9", Folders: []string{}, Verdict: plugin.VerdictStricter, Looser: c.looser}}}, nil
			}}.check(t)
		var said []string
		for _, f := range got.Findings {
			if f.Kind == model.GateLockedRule {
				if !f.Fails() {
					t.Errorf("%s: %+v", name, f)
				}
				said = append(said, f.Msg)
			}
		}
		if !slices.Equal(said, c.want) {
			t.Errorf("%s: check says %q, want %q", name, said, c.want)
		}
	}
}
