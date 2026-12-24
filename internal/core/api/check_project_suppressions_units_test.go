package coreapi_test

import (
	"maps"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestANewIgnoreCommentEndsTheCheckInItsUnitAlone: of two units, one shares
// the part of a must rule and one does not. A new ignore comment ends the
// check in the first and is listed in the second.
//
// Risk: the check does not hand the judge each unit's verdicts, so a comment
// ends the check where its rule is not in force.
func TestANewIgnoreCommentEndsTheCheckInItsUnitAlone(t *testing.T) {
	t.Parallel()
	const manifest = ".gragas/manifest.json"
	files := map[string]string{
		manifest:          `{"format":1,"name":"root","parts":["go"]}` + "\n",
		"web/" + manifest: `{"format":1,"name":"web","parts":["ts"]}` + "\n",
		"a.go":            "package a\n",
		"web/b.go":        "package b\n",
	}
	work := maps.Clone(files)
	work["a.go"] += "var A = 1 //nolint\n"
	work["web/b.go"] += "var B = 1 //nolint\n"
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), work, "go", "ts")
	w.SeedRepo(w.root, porttest.Repo{Index: work,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: files}}})
	a := asked()
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	a.BaseRef = "origin/main"
	a.Files.Manifest = manifest
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	fails := map[string]bool{}
	for _, f := range got.Findings {
		if f.Kind == model.GateWaiverSuppression || f.Kind == model.GateCounts {
			fails[f.File] = f.Fails()
		}
	}
	if want := (map[string]bool{"a.go": true, "web/b.go": false}); !maps.Equal(fails, want) {
		t.Errorf("the comments' findings fail %v, want %v: %+v", fails, want, got.Findings)
	}
}
