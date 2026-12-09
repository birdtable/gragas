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

func upgradeWaiver(id, rule string, state model.WaiverState) model.Waiver {
	return model.Waiver{ID: id, Rule: rule, Path: "internal/legacy", State: state}
}

func upgradeIn() project.UpgradeInput {
	return project.UpgradeInput{Rulebook: "acme", From: "1.2.0", To: "1.3.0", Old: upgradeFrom(), New: upgradeTo()}
}

func sectionOf(t *testing.T, secs []model.Section, title string) []string {
	t.Helper()
	for _, s := range secs {
		if s.Title == title {
			return s.Lines
		}
	}
	return nil
}

// TestAnUpgradePlanSaysWhatEachRuleDoesAndWritesNothing: the plan's delta is
// the lock's release, its first line the step it crosses, then each rule
// that moves, read from the two releases' own rules, and what is written
// where says nothing is. Risk: a rule that moves left out of the plan, or a
// plan that claims to write a file it does not.
func TestAnUpgradePlanSaysWhatEachRuleDoesAndWritesNothing(t *testing.T) {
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
	if w := sectionOf(t, secs, project.UpgradeWritten); len(w) != 1 || !strings.HasPrefix(w[0], "nothing") {
		t.Errorf("what is written where = %q, want nothing", w)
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

// TestAWaiverIsRedundantOnlyByTheReleasesOwnRules (S71): a waiver is
// redundant when the rule it names is gone, replaced or retired in the pin's
// release, and re-keyed when that release holds it under another id. A
// closed waiver, one of a rule the lock's release does not hold or holds
// retired, and one of a rule that stays are not the move's. The changelog
// says nothing that decides: an entry naming a rule retired that the
// release holds active makes no waiver redundant. Risk: a waiver dropped
// because a fetched changelog said so.
func TestAWaiverIsRedundantOnlyByTheReleasesOwnRules(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.Waivers = []model.Waiver{
		upgradeWaiver("w-1", "go.wrap.1", model.WaiverActive),
		upgradeWaiver("w-2", "go.old.2", model.WaiverActive),
		upgradeWaiver("w-3", "go.dead.3", model.WaiverExpired),
		upgradeWaiver("w-4", "go.gone.4", model.WaiverActive),
		upgradeWaiver("w-5", "go.tight.5", model.WaiverActive),
		upgradeWaiver("w-6", "go.past.6", model.WaiverActive),
		upgradeWaiver("w-7", "go.gone.4", model.WaiverClosed),
		upgradeWaiver("w-8", "go.nowhere.9", model.WaiverActive),
	}
	in.Changelog = []model.ChangelogEntry{{Release: "1.3.0", Entity: "go.tight.5", Change: model.ChangeRetired, ConsumerAction: "drop its waivers"}}
	_, secs := project.PlanUpgrade(in)
	got := sectionOf(t, secs, project.UpgradeRekeyed)
	want := []string{
		"waiver w-1 of go.wrap.1 for internal/legacy: re-keyed: go.wrap.1 is go.errors.7 in 1.3.0",
		"waiver w-2 of go.old.2 for internal/legacy: redundant: go.old.2 is replaced by go.new.8 in 1.3.0",
		"waiver w-3 of go.dead.3 for internal/legacy: redundant: go.dead.3 is retired in 1.3.0",
		"waiver w-4 of go.gone.4 for internal/legacy: redundant: go.gone.4 is gone from 1.3.0",
	}
	if !slices.Equal(got, want) {
		t.Errorf("re-keyed or orphaned =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestConsumerActionsAreTheReleasesAfterTheLocksUpToThePins: an entry of the
// lock's release or before, or after the pin's, is not the move's; one
// without an action is not shown. Risk: an action already taken asked again,
// or one of a release not applied shown as owed.
func TestConsumerActionsAreTheReleasesAfterTheLocksUpToThePins(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.Changelog = []model.ChangelogEntry{
		{Release: "1.2.0", Entity: "go.wrap.1", Change: model.ChangeChanged, ConsumerAction: "already done"},
		{Release: "1.2.1", Entity: "go.wrap.1", Change: model.ChangeChanged, ConsumerAction: "rename the waiver", Remedy: "gragas waive", Diff: "https://example.test/d"},
		{Release: "1.3.0", Entity: "go.tight.5", Change: model.ChangeTightened},
		{Release: "1.3.0", Entity: "go.old.2", Change: model.ChangeRetired, ConsumerAction: "move to go.new.8"},
		{Release: "1.4.0", Entity: "go.new.8", Change: model.ChangeChanged, ConsumerAction: "not yet"},
	}
	_, secs := project.PlanUpgrade(in)
	got := sectionOf(t, secs, project.UpgradeConsumers)
	want := []string{
		"1.2.1 go.wrap.1 changed: rename the waiver; remedy: gragas waive; diff: https://example.test/d",
		"1.3.0 go.old.2 retired: move to go.new.8",
	}
	if !slices.Equal(got, want) {
		t.Errorf("consumer actions =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestCheckerCodeChangesAreShownByName: added, a new publisher, a new digest
// and removed, and code that stays is not shown. Risk: a checker whose
// publisher changed passing unseen.
func TestCheckerCodeChangesAreShownByName(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.OldCode = []project.CheckerCode{{"same", "p", "sha256:a"}, {"moved", "p", "sha256:b"}, {"rebuilt", "p", "sha256:c"}, {"dropped", "p", "sha256:d"}}
	in.NewCode = []project.CheckerCode{{"same", "p", "sha256:a"}, {"moved", "q", "sha256:b"}, {"rebuilt", "p", "sha256:e"}, {"fresh", "p", "sha256:f"}}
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

// TestTheWithdrawnWordIsTheSecondLine: what this machine's list says of the
// pin's release comes straight after the move, so a withdrawn target is read
// first. Risk: a withdrawn release planned with no mark.
func TestTheWithdrawnWordIsTheSecondLine(t *testing.T) {
	t.Parallel()
	in := upgradeIn()
	in.Withdrawn = "release 1.3.0 is withdrawn, as the list read on 2026-12-01 says"
	_, secs := project.PlanUpgrade(in)
	if got := sectionOf(t, secs, project.UpgradeChanges); len(got) < 2 || got[1] != in.Withdrawn {
		t.Errorf("what changes = %q, want the withdrawn word second", got)
	}
}
