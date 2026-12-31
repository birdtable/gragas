package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// checked is what check says of the claims: its sentences and how many rules
// it counts as proven.
func (r *claimRun) checked(t *testing.T) (string, int) {
	t.Helper()
	got, err := coreapi.CheckProjectAt(t.Context(), r.ports, r.start, ".gragas/pin.json", r.ask)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Claimed) != 1 {
		t.Fatalf("check says of claims %q", got.Claimed)
	}
	return got.Claimed[0], got.ClaimedProven
}

// TestCheckSaysProvenOnlyWhileTheProofStands: check reads the record verify
// wrote and starts nothing. A rule is proven only for the very command,
// program and examples that ran, and away from CI only while the yes to the
// command is recorded; on CI the record of this run of the job is enough.
// Planted failure: the yes not asked for again; the program's digest left out
// of the record's key; a proof recorded for a claim that was not proven.
func TestCheckSaysProvenOnlyWhileTheProofStands(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	r.approve(t)
	r.answers["bad\n"] = model.Output{}
	r.claim(t)
	if said, n := r.checked(t); strings.Contains(said, "proven") || n != 0 {
		t.Errorf("a claim that did not prove is said %q, %d proven", said, n)
	}
	r.answers["bad\n"] = model.Output{Code: 1, Stdout: []byte("no-x\n")}
	r.claim(t)
	starts := len(r.started)
	if said, n := r.checked(t); !strings.Contains(said, "proven on this machine by ") || n != 1 || len(r.started) != starts {
		t.Fatalf("a proven claim is said %q, %d proven, %d starts", said, n, len(r.started)-starts)
	}
	root, files := r.files(t)
	before := files["lint.yml"]
	for _, text := range []string{"x: 2\n", before} {
		files["lint.yml"] = text
		r.world.Seed(string(root), files)
		if _, n := r.checked(t); (n == 1) != (text == before) {
			t.Errorf("with the claim's file %q, %d rules are proven", text, n)
		}
	}
	r.world.SeedClaimBinary("ktlint", "sha256:"+strings.Repeat("1", 64))
	if said, n := r.checked(t); strings.Contains(said, "proven") || n != 0 {
		t.Errorf("with another program file: %q, %d", said, n)
	}
	r.world.SeedClaimBinary("ktlint", "")
	shown, err := coreapi.ShowClaimCommands(t.Context(), r.ports, r.start, ".gragas/pin.json", r.ask)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ports.Trust.Commands().Revoke(t.Context(), shown[0].Digest); err != nil {
		t.Fatal(err)
	}
	if said, n := r.checked(t); strings.Contains(said, "proven") || n != 0 {
		t.Errorf("with the yes taken back: %q, %d", said, n)
	}
	r.ask.CI = true
	if said, n := r.checked(t); !strings.Contains(said, "proven on this machine by ") || n != 1 {
		t.Errorf("on CI, after verify in this job: %q, %d", said, n)
	}
}

// TestAPairNoRunCanJudgeCountsForNeitherSide: every pair that can be judged
// has to prove. One whose bad example already says the rule is named and
// counted for neither side; one a run did not come to an end on leaves the
// claim not checked, however many others proved; with no pair to judge there
// is no proof.
// Planted failure: an unfit pair held against the proof; a run cut short taken
// as unfit; a claim proven by no pair at all.
func TestAPairNoRunCanJudgeCountsForNeitherSide(t *testing.T) {
	t.Parallel()
	pairs := func(second string) claimedCommand {
		c := plainCommand()
		c.pairs = map[string]string{"1/good.go": "good\n", "1/bad.go": "bad\n", "2/good.go": "good\n", "2/bad.go": second}
		return c
	}
	named := ranClaim(t, pairs("no-x\n"))
	named.approve(t)
	got := named.claim(t)
	if got.Answer != model.ClaimProven || !strings.Contains(got.Why, "1 of 1 examples proven; example 2: ") {
		t.Errorf("with an unfit pair: %+v", got)
	}
	cut := ranClaim(t, pairs("late\n"))
	cut.approve(t)
	cut.answers["late\n"] = model.Output{Code: -1}
	if got = cut.claim(t); got.Answer != model.VerifyNotChecked || !got.Unrun {
		t.Errorf("with a run that a signal ended: %+v", got)
	}
	none := plainCommand()
	none.pairs = map[string]string{"1/good.go": "good\n", "1/bad.go": "no-x\n"}
	alone := ranClaim(t, none)
	alone.approve(t)
	if got = alone.claim(t); got.Answer != model.VerifyNotChecked || !got.Unrun {
		t.Errorf("with no pair to judge: %+v", got)
	}
}

// kinds is how the list of rules and explain say the one claim.
func (r *claimRun) kinds(t *testing.T) (listed []string, explained string) {
	t.Helper()
	got, err := coreapi.CheckProjectAt(t.Context(), r.ports, r.start, ".gragas/pin.json", r.ask)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range got.Listed {
		for _, d := range row.Differences {
			listed = append(listed, d.Kind)
		}
	}
	says, err := coreapi.ExplainProject(t.Context(), r.ports, r.start, ".gragas/pin.json", []string{"go.errors.1"}, r.ask)
	if err != nil {
		t.Fatal(err)
	}
	return listed, strings.Join(says.Changes, "\n")
}

// TestTheListAndExplainSayAProvenClaim: a claim with a proof that stands is of
// the kind proven in the list of rules, and explain says so; without one both
// say claimed.
// Planted failure: a claim said claimed once it is proven; one said proven
// before anything ran.
func TestTheListAndExplainSayAProvenClaim(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	listed, explained := r.kinds(t)
	if !slices.Equal(listed, []string{model.DiffClaimed}) || !strings.Contains(explained, "claimed by ktlint no-x") {
		t.Errorf("before verify: listed %q, explained %q", listed, explained)
	}
	r.approve(t)
	r.claim(t)
	listed, explained = r.kinds(t)
	if !slices.Equal(listed, []string{model.DiffProven}) || !strings.Contains(explained, "proven on this machine by ktlint no-x") {
		t.Errorf("after verify: listed %q, explained %q", listed, explained)
	}
}
