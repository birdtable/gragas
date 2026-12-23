package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model/plugin"
)

const (
	saidNames = "/listed/names"
	// saidFile is a checker's file whose path the cut falls in the middle of
	// the made-up name of.
	saidFile = "book/checkers/chk/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa zorb quux.js"
)

// checkedRules is the prove world's rules with a checker on the one binding.
func checkedRules(t *testing.T) string {
	t.Helper()
	rules := strings.Replace(proveRules(), "pair_path: errors.go\n", "pair_path: errors.go\n        checker: chk\n", 1)
	if rules == proveRules() {
		t.Fatal("no binding took the checker")
	}
	return rules
}

func saysFrom(t *testing.T, pw proveWorld, list string) proof.Say {
	t.Helper()
	pw.w.SeedOutside(saidNames, list)
	return coreapi.SayBeforeCut(pw.ports.Owned, saidNames)
}

// What prove, explain and a release say of a path too long to say whole hides
// a listed name that stands across the cut, with the run's func; with none the
// part of the name before the cut is shown, which holds the row to its place.
// Under a list that cannot be read no word of the path is shown.
// Risk: a listed name is shown in part.
func TestProveExplainAndReleaseHideAListedNameBeforeTheCut(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(*testing.T, proveWorld, proof.Say) string{
		"prove": func(t *testing.T, pw proveWorld, say proof.Say) string {
			t.Helper()
			ask := proveAsk(pw.root, true)
			ask.Say = say
			_, err := coreapi.Prove(t.Context(), pw.ports, ask)
			return fmt.Sprint(err)
		},
		"explain": func(t *testing.T, pw proveWorld, say proof.Say) string {
			t.Helper()
			e, err := coreapi.ExplainRule(t.Context(), pw.ports, pw.root, "go.errors.1", coreapi.ExplainAsk{Contracts: pw.ports.Schema, Say: say})
			return fmt.Sprintf("%v %+v", err, e)
		},
		"release": func(t *testing.T, pw proveWorld, say proof.Say) string {
			t.Helper()
			_, err := coreapi.AssembleBundle(t.Context(), pw.ports, coreapi.BundleAsk{Root: pw.root, Engine: "v0.1.0", Contracts: pw.ports.Schema, Say: say})
			return fmt.Sprint(err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for with, c := range map[string]struct{ list, holds string }{
				"no list":                    {holds: "checkers/chk/"},
				"a list":                     {list: "zorb quux\n", holds: "checkers/chk/"},
				"a list that cannot be read": {list: "(\n", holds: "(not shown: the names list cannot be"},
			} {
				rules := checkedRules(t)
				files := map[string]string{
					"book/checkers/chk/checker.yaml":   "format: 3\nname: chk\ntool: lint-a\npublisher: team-a\ntests: testdata\n",
					"book/checkers/chk/testdata/a.txt": "a case\n",
				}
				first := newProveWorld(t, rules, files)
				first.w.SeedSchemas("v3/checker.schema.json")
				if _, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true)); err != nil {
					t.Fatal(err)
				}
				files[proveGrid] = read(t, first.w, first.root, proveGrid)
				files[saidFile] = strings.Repeat("a", proof.MostCheckerFile+1)
				pw := newProveWorld(t, rules, files)
				pw.w.SeedSchemas("v3/checker.schema.json")
				var say proof.Say
				if c.list != "" {
					say = saysFrom(t, pw, c.list)
				}
				got := run(t, pw, say)
				if !strings.Contains(got, c.holds) {
					t.Fatalf("%s: want %q in %q", with, c.holds, got)
				}
				if strings.Contains(got, "zorb") != (c.list == "") {
					t.Errorf("%s: %q", with, got)
				}
			}
		})
	}
}

// The grid prove writes is the same with a made-up list, with none and with a
// list that cannot be read, over a tool whose fault names a listed name and an
// address with a login.
// Risk: what a message hides decides what the record of a run holds.
func TestTheNamesListChangesNoByteOfTheGrid(t *testing.T) {
	t.Parallel()
	grids := map[string]string{}
	for name, list := range map[string]string{"no func": "", "a list": "zorb quux\n", "a list of no name in it": "blat\n", "a list that cannot be read": "(\n"} {
		pw := newProveWorld(t, proveRules(), nil)
		findings := pw.standin.OnFindings
		faults := 0
		pw.standin.OnFindings = func(in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
			got, err := findings(in)
			faults++
			why := "zorb quux https://someone:zq12pw@host.example/r " + strings.Repeat("a ", 300)
			got.Ran, got.Why, got.Read = false, &why, nil
			return got, err
		}
		ask := proveAsk(pw.root, true)
		if list != "" {
			ask.Say = saysFrom(t, pw, list)
		}
		if _, err := coreapi.Prove(t.Context(), pw.ports, ask); err != nil {
			t.Fatal(name, err)
		}
		if faults == 0 {
			t.Fatal(name, "no fault was made")
		}
		grids[name] = read(t, pw.w, pw.root, proveGrid)
	}
	for name, grid := range grids {
		if grid == "" || grid != grids["no func"] {
			t.Errorf("%s: the grid is empty or not the one with no func: %q, want %q", name, grid, grids["no func"])
		}
	}
}
