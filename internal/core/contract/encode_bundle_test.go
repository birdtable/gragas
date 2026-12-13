package contract_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// termBundle is a bundle of one term and one rule, with the rule's
// standing held unless noStanding.
func termBundle(noStanding bool) model.Bundle {
	b := model.Bundle{
		Contract: model.ContractVersion,
		Book: model.Book{
			Terms: []model.Term{{Slug: "gate", Definition: "the check a change passes"}},
			Rules: []model.Rule{{ID: "go.errors.1", Statement: "wrap errors", Strength: "must", Status: model.Active}},
		},
	}
	one := 1.0
	for _, n := range []string{"rules-held", "entries-explained", "proof-pass-rate", "completeness", "review-currency", "attention-size", "days-to-active-median"} {
		b.Health = append(b.Health, model.BundleNumber{Name: n, Value: &one})
	}
	if !noStanding {
		b.Held = []model.Held{{Rule: "go.errors.1", Standing: model.StandingEnforced}}
	}
	return b
}

// TestTheBundleWriterRefusesARuleWithNoStanding: a rule with no standing is
// refused by name, never dropped. Control: the same bundle with its standing is
// written.
func TestTheBundleWriterRefusesARuleWithNoStanding(t *testing.T) {
	t.Parallel()
	_, err := contract.BundleDoc(termBundle(true))
	r, ok := errors.AsType[*contract.Refused](err)
	if !ok || !strings.Contains(r.Why, "rule go.errors.1: it has no standing") {
		t.Errorf("BundleDoc: %v; want a refusal naming the rule", err)
	}
	if _, err := contract.BundleDoc(termBundle(false)); err != nil {
		t.Errorf("control: the bundle with its standing: %v", err)
	}
}

// TestTheBundleWriterRefusesAHealthNumberWithNoValue: a number with no value is
// refused, naming it and why, and is never written as 0. Control: the same
// bundle with its value is written.
func TestTheBundleWriterRefusesAHealthNumberWithNoValue(t *testing.T) {
	t.Parallel()
	b := termBundle(false)
	b.Health[2] = model.BundleNumber{Name: "proof-pass-rate", Reason: "no proof has run"}
	_, err := contract.BundleDoc(b)
	r, ok := errors.AsType[*contract.Refused](err)
	if !ok || !strings.Contains(r.Why, "the health number proof-pass-rate, which has no value (no proof has run)") {
		t.Errorf("BundleDoc: %v; want a refusal naming proof-pass-rate and why", err)
	}
	doc, err := contract.BundleDoc(termBundle(false))
	if err != nil || len(doc.Health.Numbers) != 7 || doc.Release.Health == nil {
		t.Errorf("control: the bundle with every value: %d numbers, %v", len(doc.Health.Numbers), err)
	}
}

// TestABundleWithAGapWritesNothing: EncodeBundle refuses while a gap is open,
// naming the field and why, before it reads a schema.
func TestABundleWithAGapWritesNothing(t *testing.T) {
	t.Parallel()
	b := termBundle(false)
	b.Gaps = []model.BundleGap{{Field: "health", Why: "the seven numbers of the release"}}
	out, err := contract.EncodeBundle(b, contract.Schemas{})
	r, ok := errors.AsType[*contract.Refused](err)
	if !ok || out != nil || !strings.Contains(r.Why, "health (the seven numbers of the release)") {
		t.Errorf("EncodeBundle with a gap: %d bytes, %v; want a refusal naming health and why", len(out), err)
	}
}

// TestARefusedReleaseWritesNothing: EncodeBundle refuses a bundle that carries
// a refusal, naming its subject and why, ahead of its gaps. Planted failure: a
// writer that reads the gaps first, which names only them.
func TestARefusedReleaseWritesNothing(t *testing.T) {
	t.Parallel()
	b := termBundle(false)
	b.Refusals = []model.BundleRefusal{{Subject: "checker code wrapcheck-plugin", Why: "it has no tests"}}
	out, err := contract.EncodeBundle(b, contract.Schemas{})
	r, ok := errors.AsType[*contract.Refused](err)
	if !ok || out != nil || !strings.Contains(r.Why, "checker code wrapcheck-plugin: it has no tests") {
		t.Errorf("EncodeBundle with a refusal: %d bytes, %v; want a refusal naming the checker code and why", len(out), err)
	}
}

// TestAnExemptionOfBothPathsAndKindsIsRefusedAndTwoSeparateOnesReadBackAlike:
// the contract lists each path and each kind of an exemption on its own, which
// a reader takes as either, so the writer refuses one exemption of both (it
// would read back wider) and the same exemption written as one of paths and
// one of kinds is written and reads back as it was.
func TestAnExemptionOfBothPathsAndKindsIsRefusedAndTwoSeparateOnesReadBackAlike(t *testing.T) {
	t.Parallel()
	with := func(es ...model.Exemption) model.Bundle {
		b := termBundle(false)
		b.Book.Rules[0].Exemptions = es
		return b
	}
	_, err := contract.BundleDoc(with(model.Exemption{Paths: []string{"gen/**"}, Kinds: []string{"test"}, Reason: "x"}))
	if r, ok := errors.AsType[*contract.Refused](err); !ok || !strings.Contains(r.Why, "go.errors.1: an exemption of both paths and kinds") {
		t.Fatalf("BundleDoc: %v; want a refusal naming the rule and the exemption", err)
	}
	split := with(model.Exemption{Paths: []string{"gen/**"}, Reason: "x"}, model.Exemption{Kinds: []string{"test"}, Reason: "x"})
	doc, err := contract.BundleDoc(split)
	if err != nil {
		t.Fatal(err)
	}
	got := contract.BookOf(doc).Rules[0].Exemptions
	want := split.Book.Rules[0].Exemptions
	if len(got) != len(want) {
		t.Fatalf("exemptions read back = %+v, want %+v", got, want)
	}
	for i := range want {
		if !slices.Equal(got[i].Paths, want[i].Paths) || !slices.Equal(got[i].Kinds, want[i].Kinds) || got[i].Reason != want[i].Reason {
			t.Errorf("exemption %d read back = %+v, want %+v", i, got[i], want[i])
		}
	}
}
