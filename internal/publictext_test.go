package internal

import (
	"testing"

	"github.com/birdtable/gragas/internal/dev/scan"
)

// TestThePublicTextCountOnlyShrinks holds gate/public-text.txt to the file at
// the merge base with origin/main, as TestTheSuppressionsOnlyShrink holds
// suppressions.txt: the scan judges the tree by the count in the same tree,
// so without this hold a commit could raise a count, add one, or add a skip,
// and let its own hits in. A count row that is new or higher than at the
// base is red, and so is a skip row that is new (scan.GrownRows, whose test
// plants each). Before main holds the file there is no base to hold it to.
func TestThePublicTextCountOnlyShrinks(t *testing.T) {
	t.Parallel()
	now, err := scan.ParseTextBaseline([]byte(read(t, scan.PublicTextFile)))
	if err != nil {
		t.Fatal(err)
	}
	text, why, missing := osListBase(t, root, scan.PublicTextFile)
	switch {
	case missing:
		t.Log("the count is not on main yet, so it is held to no base: " + why)
		return
	case why != "":
		t.Fatal(why)
	}
	was, err := scan.ParseTextBaseline([]byte(text))
	if err != nil {
		t.Fatalf("%s at the merge base does not read, so the count cannot be held to it: %v", scan.PublicTextFile, err)
	}
	for _, p := range scan.GrownRows(now, was) {
		t.Error(p)
	}
}
