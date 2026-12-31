package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// packageLevels are a root pin and the pin of the package web, and the folders
// whose lines of base.errors.9 are compared with them.
type packageLevels struct {
	root, web string
	folders   []string
}

func packageLevelCases() map[string]packageLevels {
	return map[string]packageLevels{
		"the package's line quiets it there": {"", `{"for":"rule:base.errors.9","is":"report"}`, []string{""}},
		"the package's line raises it there": {`{"for":"all","is":"report"}`, `{"for":"all","is":"error"}`, []string{"", "web"}},
	}
}

// files are the two pins and the manifest that makes web a package.
func (c packageLevels) files() map[string]string {
	root := upPin("1.0.0")
	if c.root != "" {
		root = strings.Replace(root, "{", `{"level":[`+c.root+`],`, 1)
	}
	return map[string]string{
		ownAt:                       ownThree,
		pinFile:                     root,
		"web/.gragas/pin.json":      `{"format": 1, "level": [` + c.web + `]}` + "\n",
		"web/.gragas/manifest.json": jsonLine("format: 1\nparts: [base]\n"),
	}
}

func packagesNamed(a *coreapi.ProjectAsk) {
	a.Files.Manifest, a.OpenHistory = ".gragas/manifest.json", nil
}

// handed adds to folders each folder a compare is asked about base.errors.9 in.
func handed(p *porttest.StandinPlugin, folders *[]string) {
	compare := p.OnCompare
	p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		for _, pkg := range in.Packages {
			if slices.ContainsFunc(pkg.Entries, func(e plugin.BuildEntry) bool { return slices.Contains(e.Rules, "base.errors.9") }) {
				*folders = append(*folders, pkg.Folder)
			}
		}
		return compare(in)
	}
}

// TestAnUpgradeComparesByAPackagesLevels: an upgrade compares the project's
// lines of a package by that package's level lines, as it builds them.
// Planted failure: compare is handed the root pin's lines alone.
func TestAnUpgradeComparesByAPackagesLevels(t *testing.T) {
	t.Parallel()
	for name, c := range packageLevelCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.1.0": placedText},
				spoil: mergesOwn(), files: c.files(), ask: packagesNamed}
			var got []string
			u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				t.Helper()
				handed(comparingBound(w, rootOf(t, w)), &got)
				approvesShipped(w, u.release(t, "1.1.0"))
			}
			w := upWorld(t, u)
			out := planned(t, w, u).Apply(t.Context(), "")
			if out.Word != model.Done {
				t.Fatalf("the upgrade ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
			}
			slices.Sort(got)
			if got = slices.Compact(got); !slices.Equal(got, c.folders) {
				t.Errorf("compared in %q, want %q", got, c.folders)
			}
		})
	}
}

// TestPresetComparesByAPackagesLevels: preset compares by them too.
// Planted failure: compare is handed the root pin's lines alone.
func TestPresetComparesByAPackagesLevels(t *testing.T) {
	t.Parallel()
	for name, c := range packageLevelCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn(), ask: packagesNamed}
			u.files = map[string]string{upLock: presetHolds(t, u, "")}
			maps.Copy(u.files, c.files())
			w, root, _, change := presetIn(t, u)
			var got []string
			handed(comparingBound(w, root), &got)
			ch, err := change()
			if err != nil {
				t.Fatal(err)
			}
			if out, ok := ch.Preview(t.Context()); !ok {
				t.Fatalf("the plan was not made: %+v", out)
			}
			slices.Sort(got)
			if got = slices.Compact(got); !slices.Equal(got, c.folders) {
				t.Errorf("compared in %q, want %q", got, c.folders)
			}
		})
	}
}
