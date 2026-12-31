package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckSaysAClaimAndCountsItNotHeld: check says which tool's rule claims a
// rule, in its own rows and in the list, hides a listed name there, and counts
// the rules held as it does without the claim.
// Planted failure: check or its document says nothing of the claim, or the claim adds to what is held.
func TestCheckSaysAClaimAndCountsItNotHeld(t *testing.T) {
	t.Parallel()
	bundle := oneStandinRule(t)
	check := func(changes string) model.ProjectCheck {
		t.Helper()
		got, _, err := placedProject{
			own: "d on\n", have: "d on\n", names: "quuxname\n", changes: changes, bundle: bundle,
			install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf("d on\n"), nil }
				return p
			},
		}.check(t)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	without := check("")
	got := check(`{"rule":"go.errors.1","by":{"tool":"ktlint","rule":"no-x"},"reason":"for quuxname"}`)
	const said = "claimed by ktlint no-x in . because for "
	if len(got.Claimed) != 1 || !strings.HasPrefix(got.Claimed[0], "go.errors.1: "+said) || strings.Contains(got.Claimed[0], "quuxname") {
		t.Errorf("the run says %q", got.Claimed)
	}
	if !slices.Equal(got.Exempt, without.Exempt) {
		t.Errorf("a claim is counted as exempt: %q", got.Exempt)
	}
	var listed []string
	for _, r := range got.Listed {
		for _, d := range r.Differences {
			listed = append(listed, string(r.Rule)+" "+string(d.Kind)+": "+d.ChangeSaid())
		}
	}
	if len(listed) != 1 || !strings.HasPrefix(listed[0], "go.errors.1 claimed: "+said) {
		t.Errorf("the list says %q", listed)
	}
	doc, err := contract.EncodeRules(got.PinRulebook, got.PinVersion, got.ListedSince, got.Listed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"kind": "claimed"`) {
		t.Errorf("the document holds no claim:\n%s", doc)
	}
	a, b := without.Holds, got.Holds
	if a == nil || b == nil || a.Held != b.Held || a.Half != b.Half || a.Reader != b.Reader || len(a.Open) != len(b.Open) {
		t.Errorf("held without the claim %+v, with it %+v", a, b)
	}
}

// TestAPlanOfAClaimSaysIt: the plan of a pin that gained a claim says it as put
// in, not as a skip.
// Planted failure: the plan says nothing of it, or calls it a skip.
func TestAPlanOfAClaimSaysIt(t *testing.T) {
	t.Parallel()
	pin := stdPin("1.0.0", "")
	claimed := strings.TrimSuffix(pin, "\n}\n") + ",\n  \"change\": [{\"rule\": \"std.errors.1\", \"by\": {\"tool\": \"ktlint\", \"rule\": \"no-x\"}, \"reason\": \"r\"}]\n}\n"
	u := planned120(t, pin, claimed)
	_, out := shownPlan(t, upWorld(t, u), u, "")
	said := answerSaid(t, out.Plan)
	if !strings.Contains(said, "claimed by ktlint no-x in . because r: put in") || strings.Contains(said, "skip of std.errors.1") {
		t.Errorf("the plan says: %s", said)
	}
}

// TestExplainSaysTheClaimOfARule: explain of a rule says which tool's rule the
// pin claims it by, where, and why.
// Planted failure: explain says the release's rule alone.
func TestExplainSaysTheClaimOfARule(t *testing.T) {
	t.Parallel()
	var id model.RuleID
	e := explainWorldOfBook(t, func(book *model.Book) { id = book.Rules[0].ID }, func(map[string]string) {})
	pin := strings.Replace(e.files[".gragas/pin.json"], `"tags":`, `"change": [{"rule": "`+string(id)+`", "by": {"tool": "ktlint", "rule": "no-x"}, "reason": "r"}], "tags":`, 1)
	if err := e.Ports().Writer.Replace(e.root, ".gragas/pin.json", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	e.files[".gragas/pin.json"] = pin
	got, err := e.explain(t, "", string(id))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{string(id) + " claimed by ktlint no-x in . because r"}; !slices.Equal(got.Changes, want) {
		t.Errorf("explain says the changes %q, want %q", got.Changes, want)
	}
}

// TestAClaimLeavesTheHoldsRecordAsItWas: the counts .gragas/holds.json keeps,
// which status reads, are those of the project without the claim, so a claimed
// rule that nothing else holds is neither held nor half held.
// Planted failure: a claim is counted as holding its rule.
func TestAClaimLeavesTheHoldsRecordAsItWas(t *testing.T) {
	t.Parallel()
	holds := func(changes string) model.HoldsRecord {
		t.Helper()
		got, _, err := placedProject{
			own: "d on\n", have: "d on\n", changes: changes, bundle: oneGoRule(t),
			install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf("d on\n"), nil }
				return p
			},
		}.check(t)
		if err != nil || got.Holds == nil {
			t.Fatalf("check = %+v, %v; want its holds", got.Holds, err)
		}
		if want := changes != ""; (len(got.Claimed) == 1) != want {
			t.Fatalf("claimed %q", got.Claimed)
		}
		return *got.Holds
	}
	a := holds("")
	b := holds(`{"rule":"go.errors.1","by":{"tool":"ktlint","rule":"no-x"},"reason":"r"}`)
	if b.Held != 0 || b.Half != 0 || a.Reader != b.Reader || !slices.Equal(a.Open, b.Open) {
		t.Errorf("held without the claim %+v, with it %+v", a, b)
	}
}

// TestCheckFailsOnAClaimOfARuleTheReleaseLacks: the line refuses nothing, check
// finds it as it finds a value of such a rule, and it is not counted.
// Planted failure: the pin is refused, or the line is passed over in silence.
func TestCheckFailsOnAClaimOfARuleTheReleaseLacks(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{
		own: "d on\n", have: "d on\n", bundle: oneStandinRule(t),
		changes: `{"rule":"go.gone.1","by":{"tool":"ktlint","rule":"no-x"},"reason":"r"}`,
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf("d on\n"), nil }
			return p
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Claimed) != 0 || got.ClaimedProven != 0 {
		t.Errorf("counted as claimed %q, proven %d", got.Claimed, got.ClaimedProven)
	}
	const said = "change of go.gone.1 changes nothing"
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
		return f.Kind == model.GateOrphanedWaiver && strings.HasPrefix(f.Msg, said)
	}) {
		t.Errorf("no finding says %q: %+v", said, got.Findings)
	}
}

// TestAnUpgradeThatLosesAClaimedRuleNamesTheLine: the plan is made, and names
// the line that stays.
// Planted failure: the upgrade is refused, or says nothing of the line.
func TestAnUpgradeThatLosesAClaimedRuleNamesTheLine(t *testing.T) {
	t.Parallel()
	pin := strings.TrimSuffix(stdPin("1.0.0", ""), "\n}\n") +
		",\n  \"change\": [{\"rule\": \"std.errors.3\", \"by\": {\"tool\": \"ktlint\", \"rule\": \"no-x\"}, \"reason\": \"r\"}]\n}\n"
	u := planned120(t, pin, pin)
	_, out := shownPlan(t, upWorld(t, u), u, "1.2.0")
	var lines []string
	for _, s := range out.Plan.Sections {
		if s.Title == project.UpgradeRekeyed {
			lines = append(lines, s.Lines...)
		}
	}
	const said = "change of std.errors.3: redundant, and kept: std.errors.3 is gone from 1.2.0"
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, said) }) {
		t.Errorf("the plan does not name the line: %q", lines)
	}
}
