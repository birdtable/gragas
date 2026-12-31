package coreapi_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradeOverARenamedPartWritesTheNewIDs: the release moved to gives the
// whole part std a new name, each rule keeping its old id, and the project's
// skip, change and level lines are written under the new ids. Planted failure:
// a line left under an old id.
func TestAnUpgradeOverARenamedPartWritesTheNewIDs(t *testing.T) {
	t.Parallel()
	next := upRelease(t, "1.2.0")
	id := regexp.MustCompile(`"id": ?"std\.errors\.(\d)"`)
	renamed := id.ReplaceAllString(next[format.RulebookFile], `"id":"golang.errors.$1","aliases":["std.errors.$1"]`)
	if renamed == next[format.RulebookFile] {
		t.Fatal("the release has no rule of std")
	}
	next[format.RulebookFile] = renamed
	pin := strings.Replace(upPin("1.0.0"), `"tags"`, `"skip": [{"rule": "std.errors.2","reason":"r"}],
  "change": [{"rule": "std.errors.4","value": false,"reason":"r"}],
  "level": [{"for": "rule:std.errors.1","is": "report"}],
  "tags"`, 1)
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", files: map[string]string{pinFile: pin},
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedFolderRelease(upFrom, "v1.2.0", next)
		}}
	_, said := upSaid(t, u)
	for _, want := range []string{"std.errors.2", "std.errors.4", "std.errors.1"} {
		if !slices.ContainsFunc(said[project.UpgradeRekeyed], func(s string) bool { return strings.Contains(s, want) && strings.Contains(s, "golang.errors.") }) {
			t.Errorf("the plan does not say %s is re-keyed: %q", want, said[project.UpgradeRekeyed])
		}
	}
	w := upWorld(t, u)
	if out := planned(t, w, u).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	want := strings.NewReplacer("std.errors.", "golang.errors.", `"1.0.0"`, `"1.2.0"`).Replace(pin)
	if got := upFiles(w)[pinFile]; got != want {
		t.Errorf("the pin is\n%s\nwant\n%s", got, want)
	}
}
