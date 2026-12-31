package coreapi_test

import (
	"errors"
	"github.com/birdtable/gragas/internal/model"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
)

// TestARuleMapThatDiffersIsAReleaseOfItsStep: a release that differs from the
// last in a rule map alone is a patch, whether the map is new, has another row
// or is gone, and the plan and the changelog name it by its path. The same map
// again is nothing to release: the file this release would write is held
// against the last one's, not the rulebook's own, which has another form.
//
// Risk: an archived rulebook's map is never published, and a project that
// switches is given a guess for each rule. Planted: the rules, the plugins, the
// checker code and the guides alone compared.
func TestARuleMapThatDiffersIsAReleaseOfItsStep(t *testing.T) {
	t.Parallel()
	const reason = "the same demand"
	mapped := map[string]string{archiveMap: mapOf(t, `{"left":"go.errors.1","arrived":"std.errors.1","mark":"same","reason":"`+reason+`"}`)}
	w, ask := ownerWorldOf(t, "package wrap\n", mapped)
	parentReleased(t, w, standIn(t))
	last := map[string]string{}
	for _, f := range plannedOf(t, w, ask).Files {
		last[f.Path] = string(f.Data)
	}
	if strings.Count(last[archiveMap], reason) != 1 || last[archiveMap] == mapped[archiveMap] {
		t.Fatalf("control: the release holds the map as %q; want its own form, with the reason once", last[archiveMap])
	}
	without := maps.Clone(last)
	delete(without, archiveMap)
	reworded := maps.Clone(last)
	reworded[archiveMap] = strings.Replace(last[archiveMap], reason, "nearly the same demand", 1)
	broken := maps.Clone(last)
	broken["rulemap/bad\nname.json"] = strings.Replace(last[archiveMap], "fixture-parent", "other-rules", 1)
	for name, c := range map[string]struct {
		previous, book map[string]string
		line           string
	}{
		"the same":                 {last, mapped, ""},
		"none, then none":          {without, nil, ""},
		"new":                      {without, mapped, "the rule map " + archiveMap + " is new"},
		"another row":              {reworded, mapped, "the rule map " + archiveMap + " has other contents"},
		"gone":                     {last, nil, "the rule map " + archiveMap + " is no longer shipped"},
		"a name with a line break": {broken, mapped, "is no longer shipped"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ask := ownerWorldOf(t, "package wrap\n", c.book)
			parentReleased(t, w, standIn(t))
			w.Seed("/releases/last", c.previous)
			ask.Previous = "/releases/last"
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			if c.line == "" {
				if !got.Nothing {
					t.Fatalf("plan = level %q, note %q; want nothing to release", got.Level, got.Changelog.Note)
				}
				return
			}
			if got.Nothing || got.Level != "patch" || len(got.Refused) > 0 {
				t.Fatalf("plan = nothing %v, level %q, refused %v; want a patch", got.Nothing, got.Level, got.Refused)
			}
			told, note := strings.Join(got.Told, "\n"), got.Changelog.Note
			if !strings.Contains(told, c.line) || !strings.Contains(note, c.line) || strings.Contains(told+note, "bad\nname") {
				t.Errorf("told %q, note %q; want both to say %q on one line", told, note, c.line)
			}
			if c.book != nil && plannedFile(t, got, archiveMap) != last[archiveMap] {
				t.Errorf("the release holds the map as %q; want %q", plannedFile(t, got, archiveMap), last[archiveMap])
			}
		})
	}
}

// TestAShippedRuleMapWhoseSuccessorIsNoLongerPinnedIsRefused: the last release
// holds a map that the rulebook still has, and the release the map names is not
// of the rulebook it is toward. With nothing else changed the plan is refused,
// naming both: it is neither nothing to release nor a release without the map.
//
// Risk: a published map falls out of the next release and nobody is told.
// Planted: a map whose release is of another rulebook passed over.
func TestAShippedRuleMapWhoseSuccessorIsNoLongerPinnedIsRefused(t *testing.T) {
	t.Parallel()
	const at = "rulemap/other-rules.json"
	toOther := func(text string) string { return strings.Replace(text, "fixture-parent", "other-rules", 1) }
	row := `{"left":"go.errors.1","arrived":"std.errors.1","mark":"same","reason":"the same demand"}`
	w, ask := ownerWorldOf(t, "package wrap\n", map[string]string{archiveMap: mapOf(t, row)})
	parentReleased(t, w, standIn(t))
	last := map[string]string{}
	for _, f := range plannedOf(t, w, ask).Files {
		last[f.Path] = string(f.Data)
	}
	last[at] = toOther(last[archiveMap])
	delete(last, archiveMap)

	w, ask = ownerWorldOf(t, "package wrap\n", map[string]string{at: toOther(mapOf(t, row))})
	parentReleased(t, w, standIn(t))
	w.Seed("/releases/last", last)
	ask.Previous = "/releases/last"
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err == nil {
		t.Fatalf("plan = nothing %v, level %q, refused %v; want it refused over the pin", got.Nothing, got.Level, got.Refused)
	}
	if _, refused := errors.AsType[*release.Refusal](err); !refused || !strings.Contains(err.Error(), "the release pinned for the rule map toward other-rules is the rulebook fixture-parent") {
		t.Errorf("PlanRelease: %v; want a refusal that names the map and says which rulebook is held", err)
	}
}

// plannedFile is the file of plan at the path at.
func plannedFile(t *testing.T, plan coreapi.ReleasePlan, at string) string {
	t.Helper()
	i := slices.IndexFunc(plan.Files, func(f model.File) bool { return f.Path == at })
	if i < 0 {
		t.Fatalf("the release holds no %s", at)
	}
	return string(plan.Files[i].Data)
}
