package release_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseIsNamedByItsRulebookTable: a release folder is tagged by what
// its rulebook.json states, and that file is read once.
// Risk: a tag named by a second read of a file that changed between the two.
func TestAReleaseIsNamedByItsRulebookTable(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := releaseFiles()
	files[release.RulebookTable] = aTable("tabled", version)
	asPackage(t, files, "tabled")
	root := w.Seed("/releases/"+version, files)
	reads := &readsOf{Tree: w.Ports().Tree, of: map[string]int{}}
	plan, err := release.PlanTag(reads, root, walkedAs(t, w, root, aSum), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := reads.of[release.RulebookTable]; n != 1 {
		t.Errorf("%s was read %d times, want once", release.RulebookTable, n)
	}
	if plan.Stated.Rulebook != "tabled" || plan.Tag != tag {
		t.Errorf("PlanTag = %s %s, want tabled %s", plan.Stated.Rulebook, plan.Tag, tag)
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
	files[release.RulebookTable] = `{"contract":3,"name":"tabled","version":"` + version + `"}` + "\n"
	w := porttest.NewWorld(t)
	root := w.Seed("/releases/"+version, files)
	walked := walkedAs(t, w, root, aSum)
	files[release.RulebookTable] = "{"
	w.Seed(string(root), files)
	_, err := release.PlanTag(w.Ports().Tree, root, walked, nil)
	refusedAs(t, err, release.FileChanged)
}

// TestARulebookTableOfTwoNamesIsRefused: a rulebook.json with a second name
// is not read.
// Risk: a table loaded that something else writes through its other name.
func TestARulebookTableOfTwoNamesIsRefused(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/releases/"+version, releaseFiles())
	w.Name(root, release.RulebookTable, "rulebook.copy")
	_, err := release.PlanTag(w.Ports().Tree, root, walkedAs(t, w, root, aSum), nil)
	refusedAs(t, err, release.FileNotPlain)
}

// TestARulebookTableThatDoesNotSayItsReleaseIsRefused: a rulebook.json of
// two objects, one with no contract and one with no name or version each refuse
// the tag. Risk: a release named, or its contract read, from half a table.
func TestARulebookTableThatDoesNotSayItsReleaseIsRefused(t *testing.T) {
	t.Parallel()
	line := `{"contract":3,"name":"tabled","version":"` + version + `"}` + "\n"
	for name, c := range map[string]struct{ table, says string }{
		"two objects": {line + line, "is not one object"},
		"no contract": {`{"name":"tabled","version":"` + version + `"}` + "\n", "states no contract"},
		"no name":     {`{"contract":3,"version":"` + version + `"}` + "\n", "no name or no version"},
		"no version":  {`{"contract":3,"name":"tabled"}` + "\n", "no name or no version"},
	} {
		files := releaseFiles()
		files[release.RulebookTable] = c.table
		w := porttest.NewWorld(t)
		root := w.Seed("/releases/"+version, files)
		_, err := release.PlanTag(w.Ports().Tree, root, walkedAs(t, w, root, aSum), nil)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: PlanTag = %v, want it refused saying %q", name, err, c.says)
		}
	}
}

// TestAReleasesMinimumIsReadAsItIsWritten: the minimum of a release's rulebook
// row comes back as written; none and null ask for none, and anything else that
// is no text with a word in it is what stands there, which is no version. A
// contract of another major carries it in its error.
//
// Risk: a minimum that was not read is taken as none.
func TestAReleasesMinimumIsReadAsItIsWritten(t *testing.T) {
	t.Parallel()
	for title, c := range map[string]struct{ row, want string }{
		"a version":     {`"contract":3,"min_engine":"0.5.0"`, "0.5.0"},
		"no column":     {`"contract":3`, ""},
		"null":          {`"contract":3,"min_engine":null`, ""},
		"a number":      {`"contract":3,"min_engine":5`, "5"},
		"empty text":    {`"contract":3,"min_engine":""`, "''"},
		"another major": {`"contract":99,"min_engine":"0.5.0","made_up":true`, "0.5.0"},
	} {
		files := map[string]string{release.RulebookTable: `{` + c.row + `,"name":"` + name + `","version":"` + version + `"}` + "\n"}
		got, err := fetch(t, world(t, files), fingerprintOf(files), nil)
		asks := got.List.MinEngine
		if newer, ok := errors.AsType[*release.NotReady](err); ok {
			asks = newer.MinEngine
		} else if err != nil {
			t.Errorf("%s: Fetch: %v", title, err)
		}
		if asks != c.want {
			t.Errorf("%s: the minimum is %q, want %q", title, asks, c.want)
		}
	}
}
