package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// upgradeFrom is release 1.2.0's rules: one to be re-keyed, one to be
// replaced, one to be retired, one to go, one to tighten, one retired already.
func upgradeFrom() []model.Rule {
	return []model.Rule{
		{ID: "go.wrap.1", Status: model.Active, Strength: model.Should},
		{ID: "go.old.2", Status: model.Active, Strength: model.Should},
		{ID: "go.dead.3", Status: model.Active, Strength: model.Should},
		{ID: "go.gone.4", Status: model.Active, Strength: model.Should},
		{ID: "go.tight.5", Status: model.Active, Strength: model.Should},
		{ID: "go.past.6", Status: model.Retired, Strength: model.Should},
	}
}

// upgradeTo is release 1.3.0's rules, the moves of upgradeFrom made.
func upgradeTo() []model.Rule {
	return []model.Rule{
		{ID: "go.errors.7", Aliases: []model.RuleID{"go.wrap.1"}, Status: model.Active, Strength: model.Should},
		{ID: "go.old.2", Status: model.Retired, ReplacedBy: "go.new.8", Strength: model.Should},
		{ID: "go.dead.3", Status: model.Retired, Strength: model.Should},
		{ID: "go.tight.5", Status: model.Active, Strength: model.Must},
		{ID: "go.past.6", Status: model.Retired, Strength: model.Should},
		{ID: "go.new.8", Status: model.Active, Strength: model.Should},
	}
}

func upgradeSkip(rule string) model.Skip {
	return model.Skip{Rule: rule, In: []string{"internal/legacy"}}
}

func upgradeIn() project.UpgradeInput {
	return project.UpgradeInput{Rulebook: "acme", From: "1.2.0", To: "1.3.0", Old: upgradeFrom(), New: upgradeTo(),
		Files: project.UpgradeFiles{Pin: "pin.json", Lock: "lock.json", History: "history.jsonl"}}
}

// TestAnUpgradePlanSaysWhatEachRuleDoesAndEachFileItWrites: the plan's delta
// is the lock's release, its first line the step it crosses, then each rule
// that moves, read from the two releases' own rules, and what is written
// where names the lock and the history, and no file the move leaves alone.
// Risk: a rule that moves left out of the plan, or a plan that claims to
// write a file it does not.
func TestAnUpgradePlanSaysWhatEachRuleDoesAndEachFileItWrites(t *testing.T) {
	t.Parallel()
	delta, secs := project.PlanUpgrade(upgradeIn())
	want := model.Change{Entity: "lock", Field: "release", Before: "1.2.0", After: "1.3.0"}
	if len(delta.Changes) != 1 || delta.Changes[0] != want {
		t.Fatalf("delta = %+v, want the one change %+v", delta, want)
	}
	got := sectionOf(t, secs, project.UpgradeChanges)
	wantLines := []string{
		"the lock moves from release 1.2.0 to 1.3.0 of acme: a minor release",
		"rule go.wrap.1: re-keyed as go.errors.7",
		"rule go.old.2: replaced by go.new.8",
		"rule go.dead.3: active to retired",
		"rule go.tight.5: should to must",
		"rule go.new.8: added",
		"rule go.gone.4: gone from 1.3.0",
	}
	if !slices.Equal(got, wantLines) {
		t.Errorf("what changes =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantLines, "\n"))
	}
	written := []string{
		"lock.json: release 1.3.0, its commit, its fingerprint and the digest of each of its files",
		"history.jsonl: one line for this yes",
	}
	if w := sectionOf(t, secs, project.UpgradeWritten); !slices.Equal(w, written) {
		t.Errorf("what is written where = %q, want %q", w, written)
	}
}

// TestTheStepAnUpgradeCrossesIsNamed: major, minor and patch, by the
// version's own parts. Risk: a major release shown as a patch, so a person
// applies a breaking move unwarned.
func TestTheStepAnUpgradeCrossesIsNamed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ from, to, want string }{
		{"1.2.0", "2.0.0", "a major release"},
		{"1.2.0", "1.10.0", "a minor release"},
		{"1.2.0", "1.2.3", "a patch release"},
	} {
		in := upgradeIn()
		in.From, in.To = tc.from, tc.to
		_, secs := project.PlanUpgrade(in)
		if got := sectionOf(t, secs, project.UpgradeChanges)[0]; !strings.HasSuffix(got, ": "+tc.want) {
			t.Errorf("%s to %s: %q, want it to end %q", tc.from, tc.to, got, tc.want)
		}
	}
}

// TestASkipIsRedundantOnlyByTheReleasesOwnRules (S71): a skip is redundant
// when the rule it names is gone, replaced or retired in the pin's release,
// and re-keyed when that release holds it under another id. One of a rule the
// lock's release does not hold or holds retired, and one of a rule that stays,
// are not the move's. A skip that has ended is judged like any other. The
// changelog says nothing that decides: an entry naming a rule retired that the
// release holds active makes no skip redundant. Risk: a skip dropped because a
// fetched changelog said so.
func TestASkipIsRedundantOnlyByTheReleasesOwnRules(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	ended := upgradeSkip("go.dead.3")
	ended.Until = "2020-01-01"
	in.Skips = []model.Skip{
		upgradeSkip("go.wrap.1"),
		upgradeSkip("go.old.2"),
		ended,
		{Rule: "go.gone.4"},
		upgradeSkip("go.tight.5"),
		upgradeSkip("go.past.6"),
		upgradeSkip("go.nowhere.9"),
	}
	_, secs := project.PlanUpgrade(in)
	got := sectionOf(t, secs, project.UpgradeRekeyed)
	want := []string{
		"skip of go.wrap.1 for internal/legacy: re-keyed: go.wrap.1 is go.errors.7 in 1.3.0",
		"skip of go.old.2 for internal/legacy: redundant, and kept: go.old.2 is replaced by go.new.8 in 1.3.0",
		"skip of go.dead.3 for internal/legacy: redundant, and kept: go.dead.3 is retired in 1.3.0",
		"skip of go.gone.4 for the whole project: redundant, and kept: go.gone.4 is gone from 1.3.0",
	}
	if !slices.Equal(got, want) {
		t.Errorf("re-keyed or orphaned =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestCheckerCodeChangesAreShownByName: added, a new publisher, a new digest
// and removed, and code that stays is not shown. Risk: a checker whose
// publisher changed passing unseen.
func TestCheckerCodeChangesAreShownByName(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.OldCode = []project.CheckerCode{{Name: "same", Publisher: "p", Digest: "sha256:a"}, {Name: "moved", Publisher: "p", Digest: "sha256:b"}, {Name: "rebuilt", Publisher: "p", Digest: "sha256:c"}, {Name: "dropped", Publisher: "p", Digest: "sha256:d"}}
	in.NewCode = []project.CheckerCode{{Name: "same", Publisher: "p", Digest: "sha256:a"}, {Name: "moved", Publisher: "q", Digest: "sha256:b"}, {Name: "rebuilt", Publisher: "p", Digest: "sha256:e"}, {Name: "fresh", Publisher: "p", Digest: "sha256:f"}}
	_, secs := project.PlanUpgrade(in)
	got := sectionOf(t, secs, project.UpgradeCode)
	want := []string{
		"checker code moved: publisher p to q, digest sha256:b to sha256:b",
		"checker code rebuilt by p: digest sha256:c to sha256:e",
		"checker code fresh: added, by p, digest sha256:f",
		"checker code dropped by p: removed",
	}
	if !slices.Equal(got, want) {
		t.Errorf("checker code =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestAnUpgradePlanSaysFirstHowItsTargetWasChosen: straight after the move
// come how the release was chosen, the pin's own move with the hash and where
// it comes from, what the withdrawn list says and a newer release, in that
// order and before any rule; and the delta holds the pin's version. Risk: a
// pin moved, or a newer release left behind, that the plan does not show.
func TestAnUpgradePlanSaysFirstHowItsTargetWasChosen(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.Chosen, in.Newer = "given on the command", "1.4.0"
	in.Withdrawn = "release 1.3.0 is not withdrawn, as the source's list says now"
	in.Pin = &project.PinMove{File: ".gragas/pin.json", From: "1.2.0"}
	in.Fingerprint, in.Behind = "t2:new", "which its tag states"
	delta, secs := project.PlanUpgrade(in)
	want := []string{
		"release 1.3.0 is the target: given on the command",
		"release 1.3.0 is held to fingerprint t2:new, which its tag states",
		".gragas/pin.json moves from release 1.2.0 to 1.3.0",
		in.Withdrawn,
		"the source lists release 1.4.0, newer than 1.3.0",
	}
	if got := sectionOf(t, secs, project.UpgradeChanges); len(got) < 6 || !slices.Equal(got[1:6], want) {
		t.Errorf("what changes = %q, want %q after the move", got, want)
	}
	moved := []model.Change{
		{Entity: "lock", Field: "release", Before: "1.2.0", After: "1.3.0"},
		{Entity: "pin", Field: "version", Before: "1.2.0", After: "1.3.0"},
	}
	if !slices.Equal(delta.Changes, moved) {
		t.Errorf("the delta is %+v, want %+v", delta.Changes, moved)
	}
}

// TestAnUpgradePlanNamesEachFileInTheOrderItIsWritten: with a skip to re-key,
// a state file of this machine's own and a pin that moves, each file is named,
// and the delta holds the re-keyed skip's change and none for a redundant one,
// which stays. Risk: a yes given to a plan that leaves out a file it writes, or
// claims a change it does not make.
func TestAnUpgradePlanNamesEachFileInTheOrderItIsWritten(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.Files.State = "state.json"
	in.Pin = &project.PinMove{File: "pin.json", From: "1.2.0"}
	in.Fingerprint, in.Behind = "t2:new", "which its tag does not state: it rests on your word"
	in.Skips = []model.Skip{upgradeSkip("go.wrap.1"), upgradeSkip("go.dead.3")}
	delta, secs := project.PlanUpgrade(in)
	want := []string{
		"pin.json: 1 skip re-keyed",
		"state.json: what the source withdraws, as read today",
		"pin.json: release 1.3.0",
		"lock.json: release 1.3.0, its commit, its fingerprint and the digest of each of its files",
		"history.jsonl: one line for this yes",
	}
	if got := sectionOf(t, secs, project.UpgradeWritten); !slices.Equal(got, want) {
		t.Errorf("what is written where =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := strings.Join(sectionOf(t, secs, project.UpgradeChanges), "\n"); !strings.Contains(got, "t2:new, which its tag does not state: it rests on your word") {
		t.Errorf("the plan does not say the fingerprint rests on the person:\n%s", got)
	}
	moved := []model.Change{{Entity: "skip:go.wrap.1", Field: "rule", Before: "go.wrap.1", After: "go.errors.7"}}
	if n := len(delta.Changes); n != 3 || !slices.Equal(delta.Changes[2:], moved) {
		t.Errorf("the delta = %+v, want it to end %+v", delta.Changes, moved)
	}
}

// TestRekeyedSkipsKeepEveryOtherByte (S71): a re-keyed skip names the new id,
// a redundant one and one the move leaves alone stay as written, and so does
// every other byte of the pin. Risk: a team's record of an exception dropped or
// rewritten by an upgrade.
func TestRekeyedSkipsKeepEveryOtherByte(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.Skips = []model.Skip{upgradeSkip("go.dead.3"), upgradeSkip("go.wrap.1"), upgradeSkip("go.tight.5")}
	const was = `{"skip": [ {"rule":"go.dead.3","reason":"r"},
  { "rule" : "go.wrap.1", "in":["internal/legacy"],"reason":"r"},
{"rule":"go.tight.5","reason":"r"} ], "format":1}` + "\n"
	got, err := project.RekeySkips([]byte(was), project.SkipMoves(in))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(was, `"go.wrap.1"`, `"go.errors.7"`, 1); string(got) != want {
		t.Errorf("the pin after the move =\n%s\nwant\n%s", got, want)
	}
}

// TestARekeyOfAChangedPinIsRefused: the line at a move's place names another
// rule, or is gone, so the pin is not written. Risk: an upgrade gives one
// rule's record to another.
func TestARekeyOfAChangedPinIsRefused(t *testing.T) {
	t.Parallel()
	moves := []project.SkipMove{{At: 1, Skip: model.Skip{Rule: "go.wrap.1"}, To: "go.errors.7"}}
	for name, was := range map[string]string{
		"another rule": `{"skip":[{"rule":"go.wrap.1","reason":"r"},{"rule":"go.tight.5","reason":"r"}]}`,
		"no such line": `{"skip":[{"rule":"go.wrap.1","reason":"r"}]}`,
		"no skip":      `{"format":1}`,
	} {
		out, err := project.RekeySkips([]byte(was), moves)
		if out != nil || err == nil || !strings.Contains(err.Error(), "skip 2 no longer holds the rule go.wrap.1") {
			t.Errorf("%s: RekeySkips = %s, %v; want the refusal", name, out, err)
		}
	}
}

// TestAnUpgradePlanSaysItWritesThePlacedFiles: the files the release places are
// changes of the plan's delta, and what is written where counts those that are
// written, before the lock that holds their digests. Risk: a yes that writes a
// file its plan did not say it writes.
func TestAnUpgradePlanSaysItWritesThePlacedFiles(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	change := model.Change{Entity: "placed file", Field: "presets/lint/a.yml", Before: "old", After: "new"}
	in.Placed = project.Placing{Targets: []model.Target{{Path: "a.yml"}, {Path: "b.yml"}}, Changes: []model.Change{change}, Lines: []string{"a", "b", "c"}}
	delta, secs := project.PlanUpgrade(in)
	if len(delta.Changes) != 2 || delta.Changes[1] != change {
		t.Errorf("delta = %+v, want the placed file's change after the lock's", delta)
	}
	written := []string{
		"2 placed files, each named below",
		"lock.json: release 1.3.0, its commit, its fingerprint and the digest of each of its files",
		"history.jsonl: one line for this yes",
	}
	if w := sectionOf(t, secs, project.UpgradeWritten); !slices.Equal(w, written) {
		t.Errorf("what is written where = %q, want %q", w, written)
	}
	if got := sectionOf(t, secs, project.UpgradePlaced); !slices.Equal(got, in.Placed.Lines) {
		t.Errorf("the files the release places = %q, want %q", got, in.Placed.Lines)
	}
}

// The count of the placed files reads as English for none, one and two.
func TestAnUpgradePlanCountsThePlacedFilesInWords(t *testing.T) {
	t.Parallel()
	for n, want := range []string{"", "1 placed file, named below", "2 placed files, each named below"} {
		in := upgradeIn()
		in.Placed = project.Placing{Targets: []model.Target{{Path: "a.yml"}, {Path: "b.yml"}}[:n]}
		_, secs := project.PlanUpgrade(in)
		w := sectionOf(t, secs, project.UpgradeWritten)
		if got := slices.IndexFunc(w, func(l string) bool { return strings.Contains(l, "placed file") }); (got >= 0) != (want != "") || got >= 0 && w[got] != want {
			t.Errorf("of %d: what is written where = %q, want the line %q", n, w, want)
		}
	}
}

// TestAnUpgradePlanKeepsTheOrderOfItsSections:every section a plan can have, in
// the order of spec 15.3, with the placed files among the renderings, after what
// is re-keyed. Risk: a person who reads the same plan in another order each time.
func TestAnUpgradePlanKeepsTheOrderOfItsSections(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.Skips = []model.Skip{upgradeSkip("go.wrap.1")}
	in.Placed = project.Placing{Lines: []string{"a"}}
	in.NewCode = []project.CheckerCode{{Name: "a", Publisher: "p", Digest: "sha256:1"}}
	_, secs := project.PlanUpgrade(in)
	var got []string
	for _, s := range secs {
		got = append(got, s.Title)
	}
	want := []string{project.UpgradeChanges, project.UpgradeActions, project.UpgradeWritten, project.UpgradeRekeyed, project.UpgradePlaced, project.UpgradeCode}
	if !slices.Equal(got, want) {
		t.Errorf("the sections are %q, want %q", got, want)
	}
}
