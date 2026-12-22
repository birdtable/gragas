package release_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseIsNamedByItsBundleOrElseItsRulebookTable: a folder of table
// files and no bundle is tagged by what its rulebook table states, and one
// that holds both is read by its bundle.
// Risk: a release without a bundle cannot be tagged, or a release with both
// is named by the table, which no release before it was read by.
func TestAReleaseIsNamedByItsBundleOrElseItsRulebookTable(t *testing.T) {
	t.Parallel()
	table := `{"contract":2,"name":"tabled","version":"` + version + `"}` + "\n"
	alone := releaseFiles()
	delete(alone, "bundle.json")
	alone[release.RulebookTable] = table
	both := tagFiles(aBundle(name, version, version))
	both[release.RulebookTable] = table
	for want, files := range map[string]map[string]string{"tabled": alone, name: both} {
		w := porttest.NewWorld(t)
		plan, err := release.PlanTag(w.Ports().Tree, w.Seed("/releases/"+version, files), aSum)
		if err != nil {
			t.Fatal(err)
		}
		if plan.Stated.Rulebook != want || plan.Tag != tag {
			t.Errorf("PlanTag = %s %s, want %s %s", plan.Stated.Rulebook, plan.Tag, want, tag)
		}
	}
}
