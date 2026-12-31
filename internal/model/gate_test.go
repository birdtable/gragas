package model_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestProjectKinds: the list holds each project kind once, none of the
// rulebook gate's, and a finding of a kind not on it fails nothing.
func TestProjectKinds(t *testing.T) {
	t.Parallel()
	got := model.ProjectKinds()
	want := []model.GateKind{model.GateToolConfig, model.GateTierContract, model.GateExemption,
		model.GateNames, model.GateTrackedFiles, model.GateCounts, model.GateWithdrawn,
		model.GateExpiredWaiver, model.GateOrphanedWaiver, model.GateWaiverSuppression,
		model.GateArchived, model.GateUpgradeOwed, model.GateInstalledFileDiffers, model.GateUntestedVersion,
		model.GateBaselinePastZeroBy, model.GateBaselineGrown, model.GateNoBuildInstalled, model.GateUnreadRecord, model.GateProjectCheckMissing,
		model.GateRenderingStale, model.GateRenderingEdited, model.GateRenderingMissing, model.GateWiringMissing,
		model.GatePlacedOutOfDate, model.GateNotJudged, model.GateCitedRuleMissing,
		model.GateRecordedRunRefused, model.GateRecordedRunFault, model.GateRecordedRunMissing, model.GateRecordedAskWeakened, model.GateCheckPublisher,
		model.GatePackageNotTaken, model.GatePackageNotThere, model.GateLockChanged, model.GateReleaseNotHeld,
		model.GateBaselineNoTicket, model.GateRenderingLeftOut}
	if !slices.Equal(got, want) {
		t.Fatalf("ProjectKinds = %q, want %q", got, want)
	}
	seen := map[model.GateKind]bool{}
	for _, k := range got {
		if seen[k] || slices.Contains(model.GateKinds(), k) {
			t.Errorf("kind %q is listed twice or is a kind of the rulebook's gate", k)
		}
		seen[k] = true
	}
	p := model.ProjectCheck{Findings: []model.GateFinding{{Kind: "made up"}}}
	if p.Word() != model.Done {
		t.Errorf("a finding of a kind not on the list ends %q", p.Word())
	}
}

// TestAToolNotCheckedEndsNotReadyAndARowWithNoToolDoesNot: the word of a
// project check.
func TestAToolNotCheckedEndsNotReadyAndARowWithNoToolDoesNot(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rows []model.NotChecked
		want model.Word
	}{
		"none":                        {nil, model.Done},
		"a tool":                      {[]model.NotChecked{{Tool: "golangci-lint", Bindings: 36, Msg: "not found"}}, model.NotReady},
		"no tool":                     {[]model.NotChecked{{Msg: "names: no list named"}}, model.Done},
		"no bindings":                 {[]model.NotChecked{{Tool: "task", Msg: "Taskfile.yml cannot be read as a mapping"}}, model.Done},
		"the tier contract's own row": {[]model.NotChecked{{Tool: "task", Contract: true, Msg: "Taskfile.yml cannot be read as a mapping"}}, model.NotReady},
		"both of them":                {[]model.NotChecked{{Msg: "names: no list named"}, {Tool: "taskfile", Bindings: 2, Msg: "unread"}}, model.NotReady},
	} {
		if got := (model.ProjectCheck{NotChecked: c.rows}).Word(); got != c.want {
			t.Errorf("%s: Word = %q, want %q", name, got, c.want)
		}
	}
}

// TestEachLinkKindHasItsOwnCheckID: each link kind is a gate kind, listed
// after the history's, with a SARIF check id of its own; a history kind has
// none. Risk: two kinds that a SARIF reader cannot tell apart.
func TestEachLinkKindHasItsOwnCheckID(t *testing.T) {
	t.Parallel()
	gate := model.GateKinds()
	if !slices.Equal(gate[len(gate)-len(model.LinkKinds()):], model.LinkKinds()) {
		t.Errorf("the gate kinds %v do not end with the link's", gate)
	}
	seen := map[string]bool{}
	for _, k := range model.LinkKinds() {
		id := model.LinkCheck(k)
		if id == "" || seen[id] || !strings.HasPrefix(id, model.EnginePart+".link.") {
			t.Errorf("%q has the check id %q", k, id)
		}
		seen[id] = true
	}
	if id := model.LinkCheck(model.GateTrial); id != "" {
		t.Errorf("a history kind has the check id %q", id)
	}
}
