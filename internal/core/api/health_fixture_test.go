package coreapi_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// fixtureReleases are the base fixture's releases and their dates, as its
// changelog gives them.
func fixtureReleases() []fixtureRelease {
	return []fixtureRelease{
		{"1.0.0", "2026-09-30"},
		{"1.1.0", "2026-10-31"},
		{"1.2.0", "2026-11-07"},
	}
}

type fixtureRelease struct{ version, date string }

// bundleFacts are what the health tests read of the contract's fixture
// bundle: the truth of each binding and the health it carries.
type bundleFacts struct {
	ProofGrid []struct {
		Binding string `json:"binding"`
		Result  string `json:"result"`
	} `json:"proof_grid"`
	Health struct {
		Numbers []struct {
			Name  string  `json:"name"`
			Value float64 `json:"value"`
		} `json:"numbers"`
	} `json:"health"`
}

func readBundleFacts(t *testing.T) bundleFacts {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(fixtureBundle))
	if err != nil {
		t.Fatal(err)
	}
	var f bundleFacts
	if err := json.Unmarshal(data, &f); err != nil || len(f.ProofGrid) == 0 {
		t.Fatalf("the fixture bundle: %d proof results, %v", len(f.ProofGrid), err)
	}
	return f
}

// fixtureBook is the base fixture rulebook as the format reads it.
func fixtureBook(t *testing.T) model.Book {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/terms.schema.json",
		"v3/sources.schema.json", "v3/decisions.schema.json", "v3/exclusions.schema.json", "v3/history.schema.json",
		"v3/proposals.schema.json", "v3/block.schema.json", "v3/translations.schema.json")
	p := w.Ports()
	loaded, err := format.Load(t.Context(), p.Tree, p.Schema, w.Seed("repo", filesBelow(t, fixtureBase)))
	if err != nil || len(loaded.Findings) != 0 || len(loaded.Book.Rules) == 0 {
		t.Fatalf("the base fixture: %d rules, findings %v, %v", len(loaded.Book.Rules), loaded.Findings, err)
	}
	return loaded.Book
}

// fixtureGrid is the truth of each binding of the book as the fixture
// bundle's proof grid gives it, by rule/tool/key; a binding it does not name
// is not run.
func fixtureGrid(t *testing.T, book model.Book, f bundleFacts) model.Grid {
	t.Helper()
	byName := map[string]model.Truth{}
	for _, p := range f.ProofGrid {
		byName[p.Binding] = model.Truth(p.Result)
	}
	grid := model.Grid{}
	matched := 0
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			if truth, ok := byName[string(r.ID)+"/"+b.Tool+"/"+b.Key]; ok {
				grid[b.Ref(r.ID)] = truth
				matched++
			}
		}
	}
	if matched != len(byName) {
		t.Fatalf("%d of the bundle's %d proof results name a binding of the fixture book", matched, len(byName))
	}
	return grid
}

// bookAt is the book as it stood at date, read from its history: a rule whose
// first history entry is later was not yet written, and a rule that has one
// on or before date takes the lifecycle fields its entries had set by then. A
// rule with no history entry is taken as it stands.
func bookAt(book model.Book, date string) model.Book {
	out := book
	out.Rules = nil
	for _, r := range book.Rules {
		entity, seen, written := "rule:"+string(r.ID), false, false
		at := r
		for _, h := range book.History {
			if h.Entity != entity {
				continue
			}
			seen = true
			if d, _, _ := strings.Cut(h.When, "T"); d > date {
				continue
			}
			written = true
			if h.After.Status != "" {
				at.Status = h.After.Status
			}
			at.ReviewBy, at.ZeroBy, at.Owner = h.After.ReviewBy, h.After.ZeroBy, h.After.Owner
		}
		if seen && !written {
			continue
		}
		if !seen {
			at = r
		}
		out.Rules = append(out.Rules, at)
	}
	return out
}

// fixtureHealth is the health of the book at one release: its standing from
// the grid, its coverage and its attention at the release date.
func fixtureHealth(t *testing.T, book model.Book, grid model.Grid, date string) release.HealthSets {
	t.Helper()
	held, err := link.Derive(book, grid, model.Chain{})
	if err != nil {
		t.Fatal(err)
	}
	return release.Health(release.HealthInputs{
		Date:      date,
		Book:      book,
		Grid:      grid,
		Coverage:  link.Coverage(book, held, nil),
		Attention: lifecycle.Attend(book, held, date),
	})
}

// shown is a number as a person reads it: its value to the places it has, or
// unknown and why.
func shown(n release.HealthNumber) string {
	if n.Value == nil {
		return "unknown (" + n.Unknown + ")"
	}
	return strconv.FormatFloat(*n.Value, 'f', -1, 64)
}

// TestTheHealthOfTheFixtureAtEachReleaseIsItsGolden (tests.generated.5): the
// base fixture at 1.0.0, 1.1.0 and 1.2.0, each book as its history had it at
// the release date and proved by the bundle's proof grid.
func TestTheHealthOfTheFixtureAtEachReleaseIsItsGolden(t *testing.T) {
	t.Parallel()
	facts := readBundleFacts(t)
	book := fixtureBook(t)
	grid := fixtureGrid(t, book, facts)
	var b strings.Builder
	for _, r := range fixtureReleases() {
		at := bookAt(book, r.date)
		fmt.Fprintf(&b, "%s (%s), %d rules\n", r.version, r.date, len(at.Rules))
		for _, n := range fixtureHealth(t, at, grid, r.date).Own {
			fmt.Fprintf(&b, "  %-22s %s\n", n.Name, shown(n))
		}
	}
	configtest.Golden(t, "health/fixture.golden", []byte(b.String()))
}

// TestTheFixtureBundleCarriesTheEnginesHealthOfItsRelease: the 1.2.0 numbers
// the bundle carries are the engine's, save the attention size, which the
// bundle counts over its README's kinds (a blocked binding, no missing owner,
// a missing decision read from the history) and the engine over the
// attention listing's.
func TestTheFixtureBundleCarriesTheEnginesHealthOfItsRelease(t *testing.T) {
	t.Parallel()
	facts := readBundleFacts(t)
	book := fixtureBook(t)
	releases := fixtureReleases()
	last := releases[len(releases)-1]
	got := fixtureHealth(t, bookAt(book, last.date), fixtureGrid(t, book, facts), last.date).Own
	if len(got) != len(facts.Health.Numbers) {
		t.Fatalf("the engine gives %d numbers, the bundle carries %d", len(got), len(facts.Health.Numbers))
	}
	for i, n := range facts.Health.Numbers {
		if model.HealthName(n.Name) != got[i].Name {
			t.Errorf("number %d is %s in the bundle, %s from the engine", i, n.Name, got[i].Name)
			continue
		}
		if got[i].Name == model.HealthAttentionSize {
			continue
		}
		if got[i].Value == nil || *got[i].Value != n.Value {
			t.Errorf("%s = %v in the bundle, %s from the engine", n.Name, n.Value, shown(got[i]))
		}
	}
}
