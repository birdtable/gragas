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
		return s.oldIDStop(arrived, project.SwitchInput{})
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
		"an old finding recorded in": func(s *switchWrite) { s.moves.Stayed = []model.BaselineRow{{Rule: old}} },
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

// TestASwitchReadsAComment: a comment that already names a rule of the target
// passes, and one whose number the rulebook left gave to another rule does not.
// Risk: a comment that leaves out a rule nobody chose.
func TestASwitchReadsAComment(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("p", map[string]string{})
	arrived := []model.Rule{{ID: "std.errors.1"}, {ID: "std.errors.2"}}
	move := project.SwitchInput{From: project.SwitchSide{Rulebook: "acme", Rules: []model.Rule{{ID: "std.errors.2"}}}}
	of := func(word string) error {
		pin := model.Pin{Rulebook: "globex", Source: "src", Version: "1.0.0"}
		s := switchWrite{left: project.Loaded{Root: root, PinPath: ".gragas/pin.json", Pin: pin},
			r: upgradeRead{word: switchWord, p: w.Ports(), l: project.Loaded{Pin: pin}}, seen: &weakerSeen{}}
		s.seen.comments.found = []audit.Counted{{File: "a.go", Line: 7, Text: "//nolint:errcheck // " + word}}
		return s.oldIDStop(arrived, move)
	}
	if err := of("std.errors.1"); err != nil {
		t.Errorf("a comment that names a new rule is refused: %v", err)
	}
	if err := of("std.errors.2"); err == nil || !strings.Contains(err.Error(), "names std.errors.2, which is another rule in globex") {
		t.Errorf("got %v, want the number of another rule refused", err)
	}
}

// TestASwitchReadsAnOldIDOfARetiredRule: a line that names an earlier id of a
// rule the rulebook left retired, a number the target gives another rule, is
// refused.
// Risk: a skip or a comment that comes to leave out a rule nobody chose.
func TestASwitchReadsAnOldIDOfARetiredRule(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("p", map[string]string{})
	arrived := []model.Rule{{ID: "std.errors.1"}}
	move := project.SwitchInput{From: project.SwitchSide{Rulebook: "acme", Rules: []model.Rule{
		{ID: "std.errors.9", Aliases: []model.RuleID{"std.errors.1"}, Status: model.Retired}}}}
	pin := model.Pin{Rulebook: "globex", Source: "src", Version: "1.0.0", Skips: []model.Skip{{Rule: "std.errors.1", Line: 4}}}
	s := switchWrite{left: project.Loaded{Root: root, PinPath: ".gragas/pin.json", Pin: pin},
		r: upgradeRead{word: switchWord, p: w.Ports(), l: project.Loaded{Pin: pin}}, seen: &weakerSeen{}}
	s.seen.comments.found = []audit.Counted{{File: "a.go", Line: 7, Text: "//nolint:errcheck // std.errors.1"}}
	err := s.oldIDStop(arrived, move)
	for _, want := range []string{"the skip on line 4", "the comment on line 7 of a.go"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %s refused", err, want)
		}
	}
}

// TestASwitchsPairsOfAReplacedRuleGoTogether: pairs lead to a rule that an
// own rule replaces, by the old id of a pair or by one the rule had in its own
// release, and the book is built.
// Risk: a pin the switch wrote itself, which every later build refuses.
func TestASwitchsPairsOfAReplacedRuleGoTogether(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		had   []model.RuleID
		pairs []model.PinPair
	}{
		"by the old id of a pair":     {nil, []model.PinPair{{Old: "a.1", New: "g.1"}, {Old: "a.2", New: "g.1"}}},
		"by an id of its own release": {[]model.RuleID{"a.1"}, []model.PinPair{{Old: "a.2", New: "g.1"}}},
		"as the new side of a pair":   {[]model.RuleID{"a.1"}, []model.PinPair{{Old: "a.2", New: "a.1"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			release := model.Book{Rules: []model.Rule{{ID: "g.1", Aliases: c.had, Status: model.Active}, {ID: "g.3", Status: model.Active}}}
			pairs := append(c.pairs, model.PinPair{Old: "a.3", New: "g.3"})
			paired, err := project.Paired(".gragas/pin.json", release, pairs)
			if err != nil {
				t.Fatal(err)
			}
			book, _ := withOwn(paired, model.Book{Rules: []model.Rule{
				{ID: "app.x.1", Own: true, Status: model.Active, Replaces: &model.Replaces{Rule: "a.1"}}}})
			left := pairsNotReplaced(pairs, book.Replaced)
			if len(left) != 1 || left[0].Old != "a.3" {
				t.Errorf("the pairs left are %+v, want that of a.3 alone", left)
			}
			if _, err := project.Paired(".gragas/pin.json", book, left); err != nil {
				t.Errorf("the book is not built: %v", err)
			}
		})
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

// TestAWeakerLineOfNoRuleNamesNoOldId: a recorded line of no rule is no name a
// switch has to follow.
// Risk: a switch is refused over an empty id.
func TestAWeakerLineOfNoRuleNamesNoOldId(t *testing.T) {
	t.Parallel()
	from := namedFrom{ledger: weakerRecordPath, record: project.WeakerRecord{Lines: []project.WeakerLine{{Tool: "standin", File: "a.yml", Text: "x"}}}}
	if got := namedInRecords(from); len(got) != 0 {
		t.Errorf("named %+v, want none", got)
	}
}
