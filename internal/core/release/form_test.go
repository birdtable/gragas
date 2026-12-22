package release_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseIsNamedByItsBundleOrElseItsRulebookTable: a folder of table
// files and no bundle is tagged by what its rulebook table states, and one
// that holds both is read by its bundle, the file it is named by read once.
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
		root := w.Seed("/releases/"+version, files)
		reads := &readsOf{Tree: w.Ports().Tree, of: map[string]int{}}
		plan, err := release.PlanTag(reads, root, walkedAs(t, w, root, aSum))
		if err != nil {
			t.Fatal(err)
		}
		head := release.RulebookTable
		if _, ok := files[release.BundlePath]; ok {
			head = release.BundlePath
		}
		if reads.of[head] != 1 {
			t.Errorf("%s was read %d times, want once", head, reads.of[head])
		}
		if plan.Stated.Rulebook != want || plan.Tag != tag {
			t.Errorf("PlanTag = %s %s, want %s %s", plan.Stated.Rulebook, plan.Tag, want, tag)
		}
	}
}

// readsOf counts the reads of each file.
type readsOf struct {
	port.Tree
	of map[string]int
}

func (r *readsOf) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	r.of[p]++
	return r.Tree.ReadWithin(root, p, limit, names)
}

// TestARulebookTableAlteredAfterItsWalkIsRefusedUnparsed: a rulebook table
// that changes once the folder was walked is refused as changed, and what it
// now says, here no line of JSON, is never read.
// Risk: a release's contract taken from bytes nobody judged.
func TestARulebookTableAlteredAfterItsWalkIsRefusedUnparsed(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	delete(files, "bundle.json")
	files[release.RulebookTable] = `{"contract":2,"name":"tabled","version":"` + version + `"}` + "\n"
	w := porttest.NewWorld(t)
	root := w.Seed("/releases/"+version, files)
	walked := walkedAs(t, w, root, aSum)
	files[release.RulebookTable] = "{"
	w.Seed(string(root), files)
	_, err := release.PlanTag(w.Ports().Tree, root, walked)
	refusedAs(t, err, release.FileChanged)
}

// TestARulebookTableOfTwoNamesIsRefusedOnlyWhereItIsTheForm: a folder read by
// its bundle is tagged though its rulebook table has a second name, as in a
// folder copied by links; one read by its table is refused.
// Risk: a release refused over a file it is not read by, or a table loaded
// that something else writes through its other name.
func TestARulebookTableOfTwoNamesIsRefusedOnlyWhereItIsTheForm(t *testing.T) {
	t.Parallel()
	table := `{"contract":2,"name":"tabled","version":"` + version + `"}` + "\n"
	alone := releaseFiles()
	delete(alone, "bundle.json")
	alone[release.RulebookTable] = table
	both := tagFiles(aBundle(name, version, version))
	both[release.RulebookTable] = table
	// a folder of the bundle's name is no bundle: the table is the form
	folder := maps.Clone(alone)
	folder[release.BundlePath+"/a"] = "x\n"
	for how, c := range map[string]struct {
		files   map[string]string
		refused bool
	}{"beside a bundle": {both, false}, "the form": {alone, true}, "beside a folder of the bundle's name": {folder, true}} {
		w := porttest.NewWorld(t)
		root := w.Seed("/releases/"+version, c.files)
		w.Name(root, release.RulebookTable, "rulebook.copy")
		_, err := release.PlanTag(w.Ports().Tree, root, walkedAs(t, w, root, aSum))
		if c.refused {
			refusedAs(t, err, release.FileNotPlain)
		} else if err != nil {
			t.Errorf("%s: PlanTag = %v, want the tag planned", how, err)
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
		root := w.Seed("/releases/"+version, files)
		_, err := release.PlanTag(w.Ports().Tree, root, walkedAs(t, w, root, aSum))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: PlanTag = %v, want it refused saying %q", name, err, c.says)
		}
	}
}
