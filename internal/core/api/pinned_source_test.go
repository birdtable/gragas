package coreapi_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// hiddenAddresses are addresses model.SecretFault finds a fault in, by how
// each is spelt. Each holds the two made-up words saysHidden looks for.
func hiddenAddresses() map[string]string {
	return map[string]string{
		"no slash in it": "https://someone:kumquat-parsnip@host.example/r",
		"a slash in it":  "https://someone:kumquat/parsnip@host.example/r",
		"no scheme":      "kumquat-parsnip@host.example:org/r",
		"slashes first":  "//someone:kumquat-parsnip/r",
		"no @ in it":     "https://someone:kumquat-parsnip/r",
	}
}

// saysHidden is whether said, a whole output, holds a part of an address of
// hiddenAddresses.
func saysHidden(said string) bool {
	return strings.Contains(said, "kumquat") || strings.Contains(said, "parsnip")
}

// TestAnAddressNotShownStopsEveryReadOfThePins: a rulebook whose parent or
// import is named by an address with a user or a password in it is not
// released, and its parent is not fetched; validate names the field, its line
// and what to write. None of the four says a part of the address, in what
// they answer or in the error. Planted failure: the address judged by its
// first slash alone, or not at all.
func TestAnAddressNotShownStopsEveryReadOfThePins(t *testing.T) {
	t.Parallel()
	for spelt, source := range hiddenAddresses() {
		for field, was := range map[string]string{
			"extends.source": "https://example.com/fixture-parent.git", "extends.rulebook": "fixture-parent\n",
			"imports[0].source": "https://example.org/fixture-other.git", "imports[0].rulebook": "fixture-other\n",
		} {
			t.Run(field+"/"+spelt, func(t *testing.T) {
				t.Parallel()
				w, ask := ownerWorld(t, "package wrap\n")
				files := chainBook(t, "1.3.0")
				if !strings.Contains(files["rulebook.yaml"], was) {
					t.Fatalf("the fixture's rulebook.yaml no longer holds %q", was)
				}
				files["rulebook.yaml"] = strings.Replace(files["rulebook.yaml"], was, fmt.Sprintf("%q\n", source), 1)
				w.Seed(string(ask.Root), files)
				w.Seed(releasesCache, nil)
				p, rs := w.Ports(), parentReleases(w)

				rep, err := coreapi.LoadBookReleased(t.Context(), p, ask.Root, "", rs)
				if err != nil {
					t.Fatalf("LoadBookReleased: %v", err)
				}
				var named bool
				for _, f := range rep.Findings {
					named = named || f.File == "rulebook.yaml" && f.Line > 0 && strings.HasPrefix(f.Msg, field+" holds ") && f.Fix == model.SourceMend
				}
				if !named {
					t.Errorf("validate finds %+v; want %s named with its line and what to write", rep.Findings, field)
				}
				plan, released := coreapi.PlanRelease(t.Context(), p, ask)
				held, planned := coreapi.FetchParentPlan(t.Context(), p, ask.Root, rs, coreapi.FetchAsk{})
				got, fetched := coreapi.FetchParent(t.Context(), p, ask.Root, rs, coreapi.FetchAsk{})
				for name, err := range map[string]error{"release": released, "fetch's plan": planned, "fetch": fetched} {
					if err == nil || saysHidden(err.Error()) {
						t.Errorf("%s ends %v; want it stopped, with no part of the address", name, err)
					}
				}
				said, err := json.Marshal([]any{rep.Findings, rep.Notices, rep.Book.Identity, plan.Files, held, got})
				if err != nil || saysHidden(string(said)) {
					t.Errorf("an answer holds a part of the address, or does not write: %v", err)
				}
			})
		}
	}
}

// TestABundleCarriesNoAddressNotShown: the parent's source is left out of the
// bundle when it is one of hiddenAddresses. Planted failure: a portable
// source judged up to its first slash alone.
func TestABundleCarriesNoAddressNotShown(t *testing.T) {
	t.Parallel()
	for spelt, source := range hiddenAddresses() {
		b, _ := fixtureAssembled(t, "parity/repo", true)
		b.Book.Identity.Extends = &model.Extends{Rulebook: "base", Version: "1.0.0", Source: source}
		if doc, err := contract.BundleDoc(b); err != nil || doc.Identity.Extends.Source != "" {
			t.Errorf("%s: the bundle carries the parent's source, or fails: %v", spelt, err)
		}
	}
}

// TestCheckListsAPinWhoseAddressIsNotShownAsChanged: check over a merge base
// or a HEAD whose import has an address that is not shown lists that pin as
// changed, once, and nothing of the rest of the identity; no part of the
// address is in the document. Planted failure: the gate given the empty
// identity, so the governance and a pin that "was none" are listed.
func TestCheckListsAPinWhoseAddressIsNotShownAsChanged(t *testing.T) {
	t.Parallel()
	with := func(source string) map[string]string {
		files := checkFiles(checkRules, "")
		files["rulebook.yaml"] += fmt.Sprintf("imports:\n  - {rulebook: other, version: 1.0.0, parts: [ui], source: %q}\n", source)
		return files
	}
	const plain = "ssh://git@host.example/r"
	for spelt, source := range hiddenAddresses() {
		for name, sides := range map[string][2]string{"mended": {source, plain}, "written": {plain, source}, "its hidden part alone": {source, strings.Replace(source, "parsnip", "parsnips", 1)}} {
			w, root := checkWorld(t, checkRepo(with(sides[0]), with(sides[1])))
			w.Seed(checkRepoRoot, with(sides[1]))
			out, ref := check(t, w, root, "origin/main")
			if ref != nil || len(out.Gate) != 1 || out.Gate[0].Kind != model.GatePin || out.Gate[0].Entity != "import:other" {
				t.Errorf("%s, %s: %+v, refused %v; want the pin import:other listed alone", spelt, name, out.Gate, ref)
			}
			if said, err := json.Marshal([]any{coreapi.CheckDoc(out, 50), out}); err != nil || saysHidden(string(said)) {
				t.Errorf("%s, %s: check says a part of the address, or does not write: %v", spelt, name, err)
			}
		}
	}
}
