package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// switchOver is the switch of a project in w to release 0.9.0 of globex, which
// is files and which the releases cache holds, by the build engine.
func switchOver(t *testing.T, w *porttest.World, files map[string]string, engine string) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	const from = "https://example.com/tables.git"
	files = maps.Clone(files)
	files[release.RulebookTable] = strings.Replace(files[release.RulebookTable], `"fixture-parent"`, `"globex"`, 1)
	hash := sumOf(t, from, files)
	w.SeedRelease(from, "v0.9.0", files)
	p := w.Ports()
	want := release.Want{Source: from, Version: "0.9.0", ContentHash: hash}
	if _, err := release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, releasesCache, want, nil); err != nil {
		// a release of another contract lies in the cache all the same
		t.Logf("the fetch before the switch: %v", err)
	}
	return coreapi.Switch(t.Context(), p, model.ChangeAsk{Command: "gragas switch", Applies: "gragas switch --apply", Run: "run-1", Engine: engine}, coreapi.SwitchAsk{
		Start: switchRepo, PinFile: pinFile, Rulebook: "globex", Source: from, Version: "0.9.0", ContentHash: hash,
		Project: coreapi.ProjectAsk{Engine: engine, Releases: coreapi.Releases{Cache: releasesCache, Contracts: p.Schema}},
	})
}

// TestASwitchAsksForTheGragasItsTargetNeeds: a switch to a release that asks for
// a newer gragas ends not ready, naming the release, both versions and the one
// to install, whatever else in the release this build does not know; no table is
// loaded and the project stays as it was.
//
// Risk: a project moves to a rulebook its gragas cannot read, or a person is
// told of an unknown field and not of the gragas to install.
func TestASwitchAsksForTheGragasItsTargetNeeds(t *testing.T) {
	t.Parallel()
	for name, files := range newerReleases("0.9.0") {
		w, _, _ := switchWorld(t, "fixture-parent", "", false)
		w.SeedStore(porttest.StoreSeed{Fails: errNoStore})
		before := heldFiles(t, w, model.Root(switchRepo))
		_, r, err := switchOver(t, w, files, "v0.4.0")
		if err != nil || r == nil {
			t.Errorf("%s: ends %v, %v, want it not ready", name, r, err)
			continue
		}
		if r.Word() != model.NotReady || r.Observed() != "release 0.9.0 of globex: this gragas is 0.4.0, below the 0.5.0 the release asks for" ||
			r.Hint() != "install gragas 0.5.0 or later, and run gragas switch again" || !r.Advice() {
			t.Errorf("%s: ends %q, saying\n%s\n%s", name, r.Word(), r.Observed(), r.Hint())
		}
		if after := heldFiles(t, w, model.Root(switchRepo)); !maps.Equal(after, before) {
			t.Errorf("%s: the project now holds %v", name, after)
		}
	}
}

// TestASwitchHoldsAMinimumItCanJudge: a build at the minimum plans the switch
// and says nothing of it; one with no release number plans it and says that the
// minimum was not checked.
//
// Risk: a build is refused for a minimum it meets, or one that was not judged is
// taken as none.
func TestASwitchHoldsAMinimumItCanJudge(t *testing.T) {
	t.Parallel()
	for engine, want := range map[string][]string{
		"v0.5.0":  nil,
		"(devel)": {project.NotCheckedEngine + `: this build is "(devel)", which names no release`},
	} {
		w, _, _ := switchWorld(t, "fixture-parent", "", false)
		w.SeedStore(porttest.StoreSeed{Others: func(query string) model.StoreRows {
			rows := onePart("0.9.0")(query)
			if _, from, _ := strings.Cut(query, " FROM "); strings.Fields(from)[0] == "rulebook" {
				for _, row := range rows.Rows {
					row[1] = "globex"
				}
			}
			return rows
		}})
		c, r, err := switchOver(t, w, asksFor("0.9.0", `"contract":2,"min_engine":"0.5.0"`, nil), engine)
		if err != nil || r != nil {
			t.Errorf("%s: ends %+v, %v, want a plan", engine, r, err)
			continue
		}
		out, ok := c.Preview(t.Context())
		if !ok {
			t.Errorf("%s: no plan: %+v", engine, out)
			continue
		}
		var got []string
		for _, s := range out.Plan.Sections {
			if s.Title == project.SwitchEngine {
				got = s.Lines
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the plan says %q of the minimum, want %q", engine, got, want)
		}
	}
}
