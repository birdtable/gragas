package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/port"
)

// TestAListedNameIsHiddenBeforeAMessageIsCut: a message that names a long word
// cut to a length hides a listed name of several words first, so the cut leaves
// none of it, and the mark stands whole. With no list the word is as it is,
// and a list that cannot be read hides it.
// Risk: a listed name is shown in part.
func TestAListedNameIsHiddenBeforeAMessageIsCut(t *testing.T) {
	t.Parallel()
	pad := strings.Repeat("x", 56) + " "
	long := pad + "zorb quux"
	for _, c := range []struct {
		name, list, holds string
	}{
		{name: "a name across the cut", list: "zorb quux\n", holds: pad + `<name>`},
		{name: "no list", holds: pad + "zorb..."},
		{name: "a list with a bad line", list: "^\n", holds: "cannot be read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cfg, dir, _, _ := tablesProject(t)
			if c.list != "" {
				cfg.NamesFile = filepath.Join(t.TempDir(), "names")
				writeIn(t, filepath.Dir(cfg.NamesFile), "names", c.list)
			}
			for _, form := range [][]string{nil, {"--json"}} {
				args := append([]string{"contract", "fields", long}, form...)
				_, out, diag := ranApart(t.Context(), t, cfg, dir, runStores{plain: hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)}, args...)
				// --json writes the two marks of <name> as escapes
				said := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(out + diag)
				if !strings.Contains(said, c.holds) || c.list != "" && strings.Contains(said, "zorb") {
					t.Errorf("%v: want %q, got:\n%s", form, c.holds, said)
				}
			}
		})
	}
}

// TestTheRunsGitHidesAListedNameBeforeItCuts: the git adapters a run makes
// hide a listed name before an error cuts the word that holds it. With no list
// the word is as it is, and a list that cannot be read hides it.
// Risk: a listed name is shown in part.
func TestTheRunsGitHidesAListedNameBeforeItCuts(t *testing.T) {
	t.Parallel()
	pad := strings.Repeat("x", 72) + " "
	word := pad + "zorb quux tail"
	for _, c := range []struct {
		name, list, holds string
	}{
		{name: "a name across the cut", list: "zorb quux\n", holds: pad + "<name>"},
		{name: "no list", holds: pad + "zorb..."},
		{name: "a list with a bad line", list: "^\n", holds: "(not shown: the names list cannot be"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var cfg config.Config
			cfg.Settings.Programs.Git = configtest.Git(t)
			cfg.CacheDir = t.TempDir()
			if c.list != "" {
				cfg.NamesFile = filepath.Join(t.TempDir(), "names")
				writeIn(t, filepath.Dir(cfg.NamesFile), "names", c.list)
			}
			tree := newTree(t)
			say := coreapi.SayBeforeCut(tree, cfg.NamesFile)
			medium, err := mediumFor(cfg, tree, say)("row")
			if err != nil {
				t.Fatal(err)
			}
			history, err := historyFor(cfg, say)("row")
			if err != nil {
				t.Fatal(err)
			}
			_, _, versions := medium.Versions(t.Context(), word)
			// the history adapter is the same one, and answers as a Medium too
			both, ok := history.(port.Medium)
			if !ok {
				t.Fatalf("history is a %T", history)
			}
			_, _, again := both.Versions(t.Context(), word)
			for _, got := range []error{versions, again} {
				if got == nil || !strings.Contains(got.Error(), c.holds) || c.list != "" && strings.Contains(got.Error(), "zorb") {
					t.Errorf("want %q, got: %v", c.holds, got)
				}
			}
		})
	}
}

// TestAParentsRefusalHidesAListedName: the refusal of a parent's pin, which
// names its source cut to a length, hides a listed name first, on screen and
// in --json.
// Risk: a listed name is shown in part.
func TestAParentsRefusalHidesAListedName(t *testing.T) {
	t.Parallel()
	pad := strings.Repeat("x", 72) + " "
	cfg, _, _, _ := tablesProject(t)
	cfg.NamesFile = filepath.Join(t.TempDir(), "names")
	writeIn(t, filepath.Dir(cfg.NamesFile), "names", "zorb quux\n")
	dir := t.TempDir()
	writeIn(t, dir, "rulebook.yaml", "format: 3\nname: house\nversion: 1.0.0\nkind: overlay\nlicences:\n  rules: CC-BY-4.0\nlanguage: en\n"+
		"extends:\n  rulebook: base\n  version: 1.0.0\n  source: \""+pad+"zorb quux\"\nowners: [team-a]\ngovernance:\n  contribution: open\n  decision_required: false\n  trial_releases: 1\n  review_days: 30\n")
	writeIn(t, dir, "structure.yaml", "format: 3\nlayers:\n  - slug: language\n    name: Language\n    parts:\n      - slug: go\n        name: Go\n        concerns:\n          - slug: errors\n            name: Errors\nkinds: []\n")
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"add", "-A"}, {"commit", "-qm", "start"}, {"branch", "-f", "base"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	for _, form := range [][]string{nil, {"--json"}} {
		args := append([]string{"check"}, form...)
		_, out, diag := ranApart(t.Context(), t, cfg, dir, runStores{plain: hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)}, args...)
		said := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(out + diag)
		if !strings.Contains(said, "refused (hash-empty)") || !strings.Contains(said, pad+"<name>") || strings.Contains(said, "zorb") {
			t.Errorf("%v: got:\n%s", form, said)
		}
	}
}
