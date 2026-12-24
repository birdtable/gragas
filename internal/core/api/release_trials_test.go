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

// Risk: a query or an export counts a rule on trial in a release that did not
// ship it on trial, or counts one that is no longer on trial.
func TestTrialsAreCountedFromTheReleasesChangelog(t *testing.T) {
	t.Parallel()
	w, _ := ownerWorld(t, "package wrap\n")
	data, err := contract.EncodeChangelog(model.Changelog{Rulebook: "base", Releases: []model.ChangelogRelease{
		{Version: "1.1.0", Date: "2026-10-02", OnTrial: []model.RuleID{"go.a.1"}},
		{Version: "1.0.0", Date: "2026-10-01", OnTrial: []model.RuleID{"go.a.1", "go.a.2"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	root := w.Seed("held", map[string]string{coreapi.FolderChangelog: string(data)})
	got, err := coreapi.ReleaseTrialsOf(w.Ports(), root,
		[]release.Entry{{Path: coreapi.FolderChangelog, Digest: digest.Hex(data)}},
		[]model.Rule{{ID: "go.a.1", Status: model.Trial}, {ID: "go.a.2", Status: model.Active}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"1.0.0", "1.1.0"}; !slices.Equal(got.Releases["go.a.1"], want) {
		t.Errorf("go.a.1 lists %q, want %q", got.Releases["go.a.1"], want)
	}
	if len(got.Releases) != 1 {
		t.Errorf("a rule that is not on trial is listed: %v", got.Releases)
	}
}
