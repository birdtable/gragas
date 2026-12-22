package release_test

import (
	"strings"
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

// TestARulebookTableThatDoesNotSayItsReleaseIsRefused: a rulebook table of
// two lines, one with no contract and one with no name or version each refuse
// the tag. Risk: a release named, or its contract read, from half a table.
func TestARulebookTableThatDoesNotSayItsReleaseIsRefused(t *testing.T) {
	t.Parallel()
	line := `{"contract":2,"name":"tabled","version":"` + version + `"}` + "\n"
	for name, c := range map[string]struct{ table, says string }{
		"two lines":   {line + line, "is not one line"},
		"no contract": {`{"name":"tabled","version":"` + version + `"}` + "\n", "states no contract"},
		"no name":     {`{"contract":2,"version":"` + version + `"}` + "\n", "no name or no version"},
		"no version":  {`{"contract":2,"name":"tabled"}` + "\n", "no name or no version"},
	} {
		files := releaseFiles()
		delete(files, "bundle.json")
		files[release.RulebookTable] = c.table
		w := porttest.NewWorld(t)
		_, err := release.PlanTag(w.Ports().Tree, w.Seed("/releases/"+version, files), aSum)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: PlanTag = %v, want it refused saying %q", name, err, c.says)
		}
	}
}
