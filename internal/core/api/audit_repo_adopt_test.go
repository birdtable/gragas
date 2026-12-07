package coreapi_test

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const adoptPin = ".gragas/pin.yaml"

// adoptAudit is a repository whose merge base holds base and whose work tree
// holds head; the pin is at adoptPin.
func adoptAudit(t *testing.T, base, head map[string]string) coreapi.RepoAudit {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("repo", map[string]string{"x": "y"})
	w.SeedRepo(root, porttest.Repo{Index: head,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
	work := fstest.MapFS{}
	for p, s := range head {
		work[p] = &fstest.MapFile{Data: []byte(s)}
	}
	return coreapi.RepoAudit{History: w.Ports().History, FileNames: w.Ports().FileNames, Root: root, Src: work,
		Rules: rules(), Counting: linterCounting(), Pin: adoptPin}
}

func debt(a coreapi.RepoAudit) []coreapi.ConfigFinding {
	var out []coreapi.ConfigFinding
	for _, f := range coreapi.CheckRepo(context.Background(), a).Findings {
		if f.Key == audit.KeyDebt {
			out = append(out, f)
		}
	}
	return out
}

// shipped is the counted lines of text as the preset's own copy of the config.
func shipped(a coreapi.RepoAudit, text string) []audit.Counted {
	var tool audit.Counting
	for _, c := range a.Counting {
		tool.Configs, tool.Exclusions, tool.Directive = c.Configs, c.Exclusions, c.Directive
		for _, l := range c.Loosening {
			tool.Loosening = append(tool.Loosening, audit.Loosening{At: l.At, Values: l.Values, Unless: l.Unless})
		}
	}
	return audit.NewCounter([]audit.Counting{tool})(audit.Doc{Path: ".golangci.yml", Text: text})
}

const shippedConfig = "linters:\n  exclusions:\n    paths:\n      - third_party\n"

// TestALineThePresetShipsIsNotTheProjectsDebt: the plant adds, beside the
// preset's own exclusion, one of the project's; the control is the preset's
// alone, which is no finding.
// Risk: a project that adopts a preset is red for the preset's own lines.
func TestALineThePresetShipsIsNotTheProjectsDebt(t *testing.T) {
	t.Parallel()
	pin := map[string]string{adoptPin: "x"}
	a := adoptAudit(t, pin, map[string]string{adoptPin: "x", ".golangci.yml": shippedConfig})
	a.Shipped = shipped(a, shippedConfig)
	if len(a.Shipped) == 0 {
		t.Fatal("the control's preset ships no counted line")
	}
	if got := debt(a); len(got) != 0 {
		t.Errorf("control: findings %v for lines the preset ships", got)
	}
	a = adoptAudit(t, pin, map[string]string{adoptPin: "x", ".golangci.yml": shippedConfig + "      - generated\n"})
	a.Shipped = shipped(a, shippedConfig)
	if got := debt(a); len(got) != 1 || !strings.Contains(got[0].Missing, "generated") {
		t.Errorf("plant: findings %v, want the one project exclusion", got)
	}
}

// TestAFirstAdoptionIsNotALooseningAndALaterOneIs: new-from-rev in a config
// committed with the pin is no finding; the same line added once the merge
// base holds the pin is one.
// Risk: adopting the tool is red for the line that adopts it.
func TestAFirstAdoptionIsNotALooseningAndALaterOneIs(t *testing.T) {
	t.Parallel()
	head := map[string]string{adoptPin: "x", ".golangci.yml": "issues:\n  new-from-rev: abc123\n"}
	if got := debt(adoptAudit(t, map[string]string{"main.go": "package p\n"}, head)); len(got) != 0 {
		t.Errorf("adoption: findings %v, want none", got)
	}
	if got := debt(adoptAudit(t, map[string]string{adoptPin: "x", ".golangci.yml": "run:\n  tests: true\n"}, head)); len(got) != 1 {
		t.Errorf("later: findings %v, want the one new loosening", got)
	}
}

// TestAShallowCheckoutEndsInAFindingThatNamesTheFetchDepth: no merge base is
// a finding with fetch-depth: 0, never a row that halts the run.
// Risk: a default actions/checkout leaves check "not ready" (exit 4).
func TestAShallowCheckoutEndsInAFindingThatNamesTheFetchDepth(t *testing.T) {
	t.Parallel()
	a := adoptAudit(t, nil, map[string]string{"main.go": "package p\n"})
	a.Base = "origin/gone"
	got := debt(a)
	if len(got) != 1 || !strings.Contains(got[0].Missing, "fetch-depth: 0") {
		t.Errorf("findings %v, want the one that names fetch-depth: 0", got)
	}
	for _, n := range coreapi.CheckRepo(context.Background(), a).NotChecked {
		if strings.Contains(n.Why, "merge base") {
			t.Errorf("the run was left unjudged: %v", n)
		}
	}
}
