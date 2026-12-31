package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestASwitchNamesEveryLineThatWouldReachARuleByItsOldID: each place where a
// project writes a rule's id is named, and a line a written pair moves is not.
// Planted failure: one place left out, which every later check then follows.
func TestASwitchNamesEveryLineThatWouldReachARuleByItsOldID(t *testing.T) {
	t.Parallel()
	const old = "old.errors.1"
	w := porttest.NewWorld(t)
	root := w.Seed("p", map[string]string{project.ExemptionsFile: `{"exemptions":[{"rule":"old.errors.1","reason":"r","owner":"o","expires":"2027-01-31"}]}`})
	arrived := []model.Rule{{ID: "std.errors.1", Aliases: []model.RuleID{old}}}
	of := func(change func(*switchWrite)) error {
		pin := model.Pin{Rulebook: "globex", Source: "src", Version: "1.0.0"}
		s := switchWrite{left: project.Loaded{Root: root, PinPath: ".gragas/pin.json", Pin: pin}, ledger: ledgerFile{file: ".gragas/record.json"},
			r: upgradeRead{word: switchWord, p: w.Ports(), l: project.Loaded{Pin: pin}}, seen: &weakerSeen{}}
		change(&s)
		return s.oldIDStop(arrived)
	}
	err := of(func(*switchWrite) {})
	if err == nil || !strings.Contains(err.Error(), "a row of "+project.ExemptionsFile) {
		t.Fatalf("got %v, want the exemption named", err)
	}
	for want, change := range map[string]func(*switchWrite){
		"the change on line 3": func(s *switchWrite) { s.left.Pin.Changes = []model.PinChange{{Rule: old, Line: 3}} },
		"the level on line 4":  func(s *switchWrite) { s.left.Pin.Levels = []model.PinLevel{{For: "rule:" + old, Line: 4}} },
		"the take on line 5":   func(s *switchWrite) { s.left.Pin.Take = []model.Take{{Rule: old, Line: 5}} },
		"the take on line 6 of lib/pin.json": func(s *switchWrite) {
			s.packages = []project.PackagePin{{Path: "lib/pin.json", Pin: model.Pin{Take: []model.Take{{Rule: old, Line: 6}}}}}
		},
		"the replaces of app.errors.1": func(s *switchWrite) {
			s.own = []model.Rule{{ID: "app.errors.1", Replaces: &model.Replaces{Rule: old}}}
		},
		"a tightens of app.errors.2": func(s *switchWrite) {
			s.own = []model.Rule{{ID: "app.errors.2", Bindings: []model.Binding{{Tightens: old}}}}
		},
		"a row of the checks file": func(s *switchWrite) {
			s.left.Records.Checks = &model.HeldChecks{Checks: []model.HeldCheck{{Rule: old}}}
		},
		"a weaker line recorded in":  func(s *switchWrite) { s.record.Comments = []project.WeakerLine{{Rule: old}} },
		"an old finding recorded in": func(s *switchWrite) { s.moves.Baselines = []model.BaselineRow{{Rule: old}} },
		"the comment on line 7 of a.go": func(s *switchWrite) {
			s.seen.comments.found = []audit.Counted{{File: "a.go", Line: 7, Text: "//nolint:errcheck // " + old + "."}}
		},
		"cannot be told": func(s *switchWrite) { s.seen.comments.why = "no history is read" },
	} {
		if err := of(change); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q said", err, want)
		}
	}
	moved := of(func(s *switchWrite) {
		s.left.Pin.Skips = []model.Skip{{Rule: old, Line: 9}}
		s.moves.Skips = []project.SkipMove{{Skip: s.left.Pin.Skips[0], To: "std.errors.1"}}
	})
	if moved != nil && strings.Contains(moved.Error(), "the skip on line 9") {
		t.Errorf("a line a pair moves is named: %v", moved)
	}
}

// TestASwitchGoesOnWhereGitNeverTrackedAFile: with nothing ever tracked no
// merge base holds a comment, so their being unread refuses nothing.
//
// Risk: no new project can switch or upgrade before its first commit.
func TestASwitchGoesOnWhereGitNeverTrackedAFile(t *testing.T) {
	t.Parallel()
	w := upgradeWrite{seen: &weakerSeen{comments: commentSeen{why: noneTracked}}}
	w.r = upgradeRead{word: switchWord}
	if got, err := w.namedInComments(); err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v; want it to go on with no comment", got, err)
	}
}
