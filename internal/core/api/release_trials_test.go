package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// Risk: a query or an export counts a trial from the bundle although the
// release's trials.json lists other releases for it.
func TestTrialsJSONIsReadOverTheBundleWhereTheyDiffer(t *testing.T) {
	t.Parallel()
	w, _ := ownerWorld(t, "package wrap\n")
	data, err := contract.EncodeTrials(map[model.RuleID][]string{"go.a.1": {"1.0.0"}, "go.a.2": {"1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	root := w.Seed("held", map[string]string{coreapi.FolderTrials: string(data)})
	got, err := coreapi.ReleaseTrialsOf(w.Ports(), root,
		[]release.Entry{{Path: coreapi.FolderTrials, Digest: digest.Hex(data)}},
		map[model.RuleID][]string{"go.a.1": {"9.9.9"}},
		[]model.Rule{{ID: "go.a.1", Status: model.Trial}, {ID: "go.a.2", Status: model.Active}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"1.0.0"}; !slices.Equal(got.Releases["go.a.1"], want) {
		t.Errorf("go.a.1 lists %q, want trials.json's %q", got.Releases["go.a.1"], want)
	}
	if len(got.Releases) != 1 {
		t.Errorf("a rule that is not on trial is listed: %v", got.Releases)
	}
}
