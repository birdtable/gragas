package coreapi_test

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// wordedWorld is upWorld with the shipped CI words beside the schemas.
func wordedWorld(t *testing.T, u upProject) *porttest.World {
	t.Helper()
	words, err := os.ReadFile("../../host/assets/" + coreapi.CIWordsFile)
	if err != nil {
		t.Fatal(err)
	}
	assets := realContractSchemas(t)
	assets[coreapi.CIWordsFile] = string(words)
	w := upWorld(t, u)
	w.SeedAssets(assets)
	return w
}

// TestAnUpgradeMovesTheGragasRowWithNoNewerRulebook: a lock at the newest
// release of the rulebook still takes the sums of a newer gragas from the named
// file, and without the file there is nothing to upgrade. Risk: a project whose
// rulebook rests keeps CI on an old gragas for good.
func TestAnUpgradeMovesTheGragasRowWithNoNewerRulebook(t *testing.T) {
	t.Parallel()
	var sums strings.Builder
	for _, system := range []string{"darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64"} {
		sums.WriteString(strings.Repeat("a", 64) + "  gragas_9.0.0_" + system + ".tar.gz\n")
	}
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0"}
	for name, data := range map[string][]byte{"with the file": []byte(sums.String()), "without it": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := wordedWorld(t, u)
			ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
				coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Checksums: data, Build: "v9.0.0", Project: u.asked(w)})
			if data == nil {
				if r != nil || !errors.Is(err, coreapi.ErrNothingToUpgrade) {
					t.Fatalf("got %+v, %v; want nothing to upgrade", r, err)
				}
				return
			}
			if r != nil || err != nil {
				t.Fatalf("got %+v, %v; want a plan", r, err)
			}
			out, ok := ch.Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", out)
			}
			if !slices.ContainsFunc(out.Plan.Sections, func(s model.Section) bool {
				return slices.Contains(s.Lines, "the lock holds gragas 9.0.0 to these sums")
			}) {
				t.Errorf("the plan says %+v, want the sums of gragas 9.0.0 in it", out.Plan.Sections)
			}
			const first = "the lock keeps release 1.0.0 of fixture-parent, and takes a gragas row, for gragas 9.0.0"
			if got := out.Plan.Sections[0].Lines[0]; got != first {
				t.Errorf("the plan begins %q, want %q", got, first)
			}
			if got := ch.CI(); len(got.Lines) != 1 || got.Lines[0].Text != "gragas check --ci" || len(got.Files) > 0 {
				t.Errorf("the lock's first gragas row says of a project with no CI %+v, want the line alone, as init says it", got)
			}
			row := model.Change{Entity: "lock", Field: "gragas", After: "9.0.0"}
			if !slices.Contains(out.Plan.Delta.Changes, row) {
				t.Errorf("the delta is %+v, want %+v in it", out.Plan.Delta.Changes, row)
			}
		})
	}
}

// TestAnUpgradeSaysWhichGragasTheRowMovesFrom: a lock that names an older gragas
// has its row moved, and the plan's first line and the delta name both. Risk: a
// lock leaves the gragas CI runs and the plan reads as one that adds a row.
func TestAnUpgradeSaysWhichGragasTheRowMovesFrom(t *testing.T) {
	t.Parallel()
	var sums strings.Builder
	for _, system := range []string{"darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64"} {
		sums.WriteString(strings.Repeat("a", 64) + "  gragas_9.0.0_" + system + ".tar.gz\n")
	}
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0"}
	r := u.release(t, "1.0.0")
	old := strings.Repeat("d", 64)
	u.files = map[string]string{upLock: lockWith(t, upLockOf("1.0.0", porttest.TreeSum(r), r), func(l *model.LockRecord) {
		l.Gragas = model.LockGragas{Version: "8.1.0", Sums: model.GragasSums{DarwinArm64: old, LinuxAmd64: old, LinuxArm64: old, WindowsAmd64: old}}
	})}
	w := wordedWorld(t, u)
	ch, ref, err := coreapi.Upgrade(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
		coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Checksums: []byte(sums.String()), Build: "v9.0.0", Project: u.asked(w)})
	if ref != nil || err != nil {
		t.Fatalf("got %+v, %v; want a plan", ref, err)
	}
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	const first = "the lock keeps release 1.0.0 of fixture-parent, and its gragas row moves from gragas 8.1.0 to 9.0.0"
	if got := out.Plan.Sections[0].Lines[0]; got != first {
		t.Errorf("the plan begins %q, want %q", got, first)
	}
	if got := ch.CI(); !reflect.DeepEqual(got, model.ProjectWiring{}) {
		t.Errorf("a row that moves speaks of the CI again: %+v", got)
	}
	if row := (model.Change{Entity: "lock", Field: "gragas", Before: "8.1.0", After: "9.0.0"}); !slices.Contains(out.Plan.Delta.Changes, row) {
		t.Errorf("the delta is %+v, want %+v in it", out.Plan.Delta.Changes, row)
	}
}
