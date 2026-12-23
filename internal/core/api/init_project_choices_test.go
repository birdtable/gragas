package coreapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pickerBundle is the stand-in bundle with a structure of two layers and
// three parts, and rules in each: std.errors.1 and .4 are held by a tool, .2
// and .3 by nothing, .5 is retired, web.forms.1 has a tool, and
// database.sql.1 is held by review alone.
func pickerBundle(t *testing.T) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(standIn(t)), &doc); err != nil {
		t.Fatal(err)
	}
	doc["structure"] = map[string]any{
		"kinds": []any{},
		"layers": []any{
			map[string]any{"slug": "base", "name": "Base", "order": 1},
			map[string]any{"slug": "stack", "name": "Stack", "order": 2},
		},
		"parts": []any{
			map[string]any{"slug": "std", "name": "Standard", "layer": "base", "order": 1},
			map[string]any{"slug": "web", "name": "Web", "layer": "stack", "order": 2},
			map[string]any{"slug": "database", "name": "Database", "layer": "stack", "order": 3},
		},
	}
	rules, _ := doc["rules"].([]any)
	for _, id := range []string{"web.forms.1", "database.sql.1"} {
		rules = append(rules, map[string]any{"id": id, "statement": "A rule.", "strength": "must", "status": "active", "standing": "planned", "origin": "authored"})
	}
	doc["rules"] = rules
	bindings, _ := doc["bindings"].([]any)
	bindings = append(bindings,
		map[string]any{"rule": "web.forms.1", "tool": "golangci-lint", "key": "forms", "target_type": "source", "value": true, "severity": "error", "rung": 1, "run_point": "commit"},
		map[string]any{"rule": "database.sql.1", "tool": "review", "key": "Is the migration reversible?", "target_type": "prose", "severity": "warning", "rung": 6, "run_point": "review"},
	)
	doc["bindings"] = bindings
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestTheReleaseGivesThePickerItsLayersAndTheSummaryItsCounts: init reads the
// release the form names, fetched into the cache and held to its hash, and
// offers its parts by layer with the base always on and the kinds the files
// show ticked; the counts are of the parts followed.
// Planted failure: a layer lost, the base part not on, or a review-only rule
// counted as held by a tool.
func TestTheReleaseGivesThePickerItsLayersAndTheSummaryItsCounts(t *testing.T) {
	t.Parallel()
	w, _, f := projectInitWorld(t, pickerBundle(t))
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	got, err := coreapi.ReadProjectChoices(t.Context(), w.Ports(), f, []string{"database"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"std", "database"}; !slices.Equal(project.Ticked(got.Layers), want) {
		t.Errorf("ticked = %v, want %v", project.Ticked(got.Layers), want)
	}
	if len(got.Layers) != 2 || got.Layers[0].Slug != "base" || len(got.Layers[1].Parts) != 2 {
		t.Errorf("layers = %+v, want base and stack with two parts", got.Layers)
	}
	// 4 active std rules, 2 held by a tool; database.sql.1 is review text alone
	if c := got.Summary([]string{"std", "database"}, nil); c != (model.Counts{Apply: 5, Tool: 2, Review: 3}) {
		t.Errorf("counts = %+v, want 5 apply, 2 by a tool, 3 by review text", c)
	}
}

// TestADryRunReadsTheReleaseIntoTheCacheAndWritesNothingUnderTheProject: the
// plan's release is fetched into the releases cache and verified, the plan
// says how many rules apply, and the project folder is as it was.
// Planted failure: a file written under the project, or no summary section.
func TestADryRunReadsTheReleaseIntoTheCacheAndWritesNothingUnderTheProject(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, pickerBundle(t))
	f.Parts = []string{"std", "database"}
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("preview = %+v", out)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a dry run wrote %v under the project", got)
	}
	var lines []string
	for _, s := range out.Plan.Sections {
		if s.Title == "the rules that apply" {
			lines = s.Lines
		}
	}
	if want := "5 rules apply to the parts followed"; len(lines) != 4 || lines[0] != want {
		t.Errorf("summary = %q, want it to open %q", strings.Join(lines, " | "), want)
	}
	if !strings.Contains(strings.Join(lines, " "), "2 are bound to a tool, which enforces them when the project runs it") || !strings.Contains(strings.Join(lines, " "), "3 are held only by review text") {
		t.Errorf("summary = %q", lines)
	}
	if _, err := cachedRoot(t.Context(), w.Ports().Medium, bookFrom, "v0.9.0"); err != nil {
		t.Errorf("the release is not in the releases cache: %v", err)
	}
}

// diesAfterTheStore is a medium whose release places the copy in the cache and
// then ends in an error, as a run killed once the store was done.
type diesAfterTheStore struct{ port.Medium }

func (d diesAfterTheStore) Release(ctx context.Context, from, version string) (model.Placed, error) {
	if _, err := d.Medium.Release(ctx, from, version); err != nil {
		return model.Placed{}, err
	}
	return model.Placed{}, errors.New("killed after the store")
}

// TestAKillDuringTheDryRunsStoreLeavesTheProjectAsItWasAndTheNextRunWhole: a
// dry run that ends once the release is stored writes nothing under the
// project, and the next dry run reads the stored copy, held to its hash, and
// plans.
// Planted failure: a file under the project after the kill, or a next run
// that refuses the copy the first stored.
func TestAKillDuringTheDryRunsStoreLeavesTheProjectAsItWasAndTheNextRunWhole(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, pickerBundle(t))
	f.Parts = []string{"std"}
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	p := w.Ports()
	p.Medium = diesAfterTheStore{p.Medium}
	l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}
	c, err := coreapi.InitProject(p, root, f, l, "run-1", "v0.0.0-test")
	if err == nil {
		if out, _ := c.Preview(t.Context()); out.Word == "" && out.Cause == nil {
			t.Fatal("a dry run whose fetch was killed ended in a plan")
		}
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a killed dry run left %v under the project", got)
	}
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("the run after the kill = %+v, want a plan from the stored copy", out)
	}
}
