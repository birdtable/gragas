package check_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/check"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheCILineInitPrintsEndsOnTheTwoKindsAlone: the words of the CI line init
// prints, read by check's own flags, name installed-file-differs and
// upgrade-owed and no other kind, so the CI run ends on a placed file that
// differs or an upgrade owed and on nothing else. Planted failure: a third
// kind added to CIFailOn, a kind dropped, or the flag's name changed so check
// reads none.
func TestTheCILineInitPrintsEndsOnTheTwoKindsAlone(t *testing.T) {
	t.Parallel()
	argv := coreapi.CIArgv()
	if len(argv) < 2 || argv[0] != "gragas" || argv[1] != "check" {
		t.Fatalf("the CI line runs %v; want gragas check", argv)
	}
	cmd := check.New(nil)
	if err := cmd.ParseFlags(argv[2:]); err != nil {
		t.Fatalf("check does not take the CI line's words %v: %v", argv[2:], err)
	}
	got, err := check.FailOnOf(cmd)
	if err != nil {
		t.Fatal(err)
	}
	want := []model.GateKind{model.GateInstalledFileDiffers, model.GateUpgradeOwed}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the CI line ends on %v; want exactly %v", got, want)
	}
}
