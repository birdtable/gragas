package configtest

import (
	"os"
	"slices"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestSettingTheTempFolderSetsEveryName: of three names handed in, each is
// set to the folder. The names are made up: which ones a system reads is
// go-proc's to say. Planted failure: the first name alone set.
//
// Risk: a test moves the temporary folder by one name, and on a system that
// reads another it runs against the account's own folder and is red there
// alone.
func TestSettingTheTempFolderSetsEveryName(t *testing.T) {
	names := []string{"MADE_UP_FIRST", "MADE_UP_SECOND", "MADE_UP_THIRD"}
	dir := testenv.TempDir(t)
	t.Setenv(names[0], "before")
	t.Setenv(names[1], "before")
	t.Setenv(names[2], "before")
	setTemp(t, slices.Values(names), dir)
	for _, name := range names {
		if got := os.Getenv(name); got != dir {
			t.Errorf("%s = %q, want %q", name, got, dir)
		}
	}
}
