package coreapi_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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
// released, and its parent is not fetched; validate names the table, its row,
// the column and what to write. None of the four says a part of the address, in what
// they answer or in the error. Planted failure: the address judged by its
// first slash alone, or not at all.
func TestAnAddressNotShownStopsEveryReadOfThePins(t *testing.T) {
	t.Parallel()
	for spelt, source := range hiddenAddresses() {
		for field, was := range map[string][2]string{
			"extends.source":      {"source", "https://example.com/fixture-parent.git"},
			"extends.rulebook":    {"other_rulebook", "fixture-parent"},
			"imports[0].source":   {"source", "https://example.org/fixture-other.git"},
			"imports[0].rulebook": {"other_rulebook", "fixture-other"},
		} {
			t.Run(field+"/"+spelt, func(t *testing.T) {
				t.Parallel()
				w, ask := ownerWorld(t, "package wrap\n")
				files := chainBook(t, "1.3.0")
				member := fmt.Sprintf("%q: %q", was[0], was[1])
				if !strings.Contains(files[format.RulebookFile], member) {
					t.Fatalf("the fixture's %s no longer holds %q", format.RulebookFile, member)
				}
				spelled, err := json.Marshal(source)
				if err != nil {
					t.Fatal(err)
				}
				files[format.RulebookFile] = strings.Replace(files[format.RulebookFile], member, fmt.Sprintf("%q: %s", was[0], spelled), 1)
				w.Seed(string(ask.Root), files)
				w.Seed(releasesCache, nil)
				p, rs := w.Ports(), parentReleases(w)

				rep, err := coreapi.LoadBookReleased(t.Context(), p, ask.Root, "", rs)
				if err != nil {
					t.Fatalf("LoadBookReleased: %v", err)
				}
				table, _, _ := strings.Cut(field, ".")
				wants := fmt.Sprintf("rulebook_%s row 1: %s holds ", strings.TrimSuffix(table, "[0]"), was[0])
				var named bool
				for _, f := range rep.Findings {
					named = named || strings.Contains(f.Msg, wants) && strings.HasSuffix(f.Msg, model.SourceMend)
				}
				if !named {
					t.Errorf("validate finds %+v; want %s named with what to write", rep.Findings, field)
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

// TestCheckSaysNoPartOfAnAddressNotShownAtEitherSide: check over a HEAD and a
// working folder whose import has an address that is not shown is refused with
// validate's finding and gates nothing. Over such a merge base it says that
// base's rulebook is refused and compares nothing with it. A HEAD still
// refused under a mended folder ends check. No answer and no error holds a part
// of the address. Planted failure: the refusal of a side quoted as it was read.
func TestCheckSaysNoPartOfAnAddressNotShownAtEitherSide(t *testing.T) {
	t.Parallel()
	with := func(source string) map[string]string {
		return checkFiles("", func(b *model.Book) {
			b.Identity.Imports = []model.Import{{Rulebook: "other", Version: "1.0.0", Parts: []string{"ui"}, Source: source}}
		})
	}
	const plain = "ssh://git@host.example/r"
	silent := func(t *testing.T, out model.RulebookCheck) {
		t.Helper()
		if said, err := json.Marshal([]any{coreapi.CheckDoc(out, 50), out}); err != nil || saysHidden(string(said)) {
			t.Errorf("check says a part of the address, or does not write: %v", err)
		}
	}
	for spelt, source := range hiddenAddresses() {
		for name, sides := range map[string][2]string{"written": {plain, source}, "its hidden part alone": {source, strings.Replace(source, "parsnip", "parsnips", 1)}} {
			t.Run(name+"/"+spelt, func(t *testing.T) {
				t.Parallel()
				w, root := checkWorld(t, checkRepo(with(sides[0]), with(sides[1])))
				w.Seed(checkRepoRoot, with(sides[1]))
				out, ref := check(t, w, root, "origin/main")
				var named bool
				for _, f := range out.Validation.Findings {
					named = named || strings.Contains(f.Msg, "rulebook_imports row 1: source holds ") && strings.HasSuffix(f.Msg, model.SourceMend)
				}
				if ref != nil || !out.Validation.Refused || !named || len(out.Gate) != 0 {
					t.Errorf("check gives %+v, gate %+v, refused %v; want the rulebook refused with the source named, and nothing gated", out.Validation, out.Gate, ref)
				}
				silent(t, out)
			})
		}
		t.Run("mended/"+spelt, func(t *testing.T) {
			t.Parallel()
			w, root := checkWorld(t, checkRepo(with(source), with(plain)))
			w.Seed(checkRepoRoot, with(plain))
			out, ref := check(t, w, root, "origin/main")
			var said bool
			for _, n := range out.Validation.Notices {
				said = said || strings.Contains(n.Msg, "the rulebook of the base "+checkBase+" is refused (")
			}
			if ref != nil || !said {
				t.Errorf("notices %+v, refused %v; want the base's rulebook said to be refused", out.Validation.Notices, ref)
			}
			silent(t, out)
		})
		t.Run("mended and not committed/"+spelt, func(t *testing.T) {
			t.Parallel()
			w, root := checkWorld(t, checkRepo(with(plain), with(source)))
			w.Seed(checkRepoRoot, with(plain))
			p := w.Ports()
			_, _, err := coreapi.CheckRulebook(t.Context(), p, coreapi.CheckAsk{Root: root, BaseRef: "origin/main",
				OpenHistory: func() (port.History, error) { return p.History, nil }})
			if err == nil || !strings.Contains(err.Error(), "HEAD's rulebook could not be read") || saysHidden(err.Error()) {
				t.Errorf("check ends %v; want HEAD's rulebook not read, with no part of the address", err)
			}
		})
	}
}
