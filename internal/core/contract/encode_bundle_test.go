package contract_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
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

// TestAReleaseWhoseHealthNumbersAreAbsentIsWritten: a young rulebook has no
// review-by on a live rule and no rule that went from proposed to active, and
// one with no rule has no number at all. Each absent number is written with its
// reason and no value, never as 0, in the bundle, its release and health.json.
// Control: the numbers that have a value keep it and carry no reason.
func TestAReleaseWhoseHealthNumbersAreAbsentIsWritten(t *testing.T) {
	t.Parallel()
	for name, absent := range map[string]map[string]string{
		"none":              {},
		"a young rulebook":  {"review-currency": "no live rule has a review-by", "days-to-active-median": "no rule went from proposed to active in the history"},
		"a book of no rule": {"rules-held": "no rules", "entries-explained": "no rules", "proof-pass-rate": "no rules", "completeness": "no rules", "review-currency": "no rules", "attention-size": "no rules", "days-to-active-median": "no rules"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := termBundle(false)
			for i, n := range b.Health {
				if why := absent[n.Name]; why != "" {
					b.Health[i] = model.BundleNumber{Name: n.Name, Reason: why}
				}
			}
			doc, err := contract.BundleDoc(b)
			if err != nil || doc.Release.Health == nil {
				t.Fatalf("BundleDoc: %v; want the bundle and its release with their health", err)
			}
			file, err := contract.EncodeHealth(b.Health)
			if err != nil {
				t.Fatalf("EncodeHealth: %v", err)
			}
			for at, h := range map[string][]byte{"health": encoded(t, doc.Health.ToCanon()), "release.health": encoded(t, doc.Release.Health.ToCanon()), "health.json": file} {
				numbers := decoded(t, h).(canon.Object)["numbers"].(canon.Array)
				if len(numbers) != 7 {
					t.Errorf("%s holds %d numbers, want 7", at, len(numbers))
				}
				for i, v := range numbers {
					want := canon.Object{"name": canon.String(b.Health[i].Name), "value": canon.Int(1)}
					if why := absent[b.Health[i].Name]; why != "" {
						want = canon.Object{"name": canon.String(b.Health[i].Name), "reason": canon.String(why)}
					}
					if !reflect.DeepEqual(v, canon.Value(want)) {
						t.Errorf("%s holds %v, want %v", at, v, want)
					}
				}
			}
		})
	}
}

// TestTheBundleWriterRefusesHealthNumbersThatAreNotTheSeven: the seven names
// stand once each, and each has a value or a reason of its own, exactly one of
// them. Any other set is refused naming the number, by the bundle and by
// health.json alike.
func TestTheBundleWriterRefusesHealthNumbersThatAreNotTheSeven(t *testing.T) {
	t.Parallel()
	one := 1.0
	for _, c := range []struct {
		name, want string
		plant      func([]model.BundleNumber) []model.BundleNumber
	}{
		{"both", "the health number proof-pass-rate, which has both a value and a reason", func(ns []model.BundleNumber) []model.BundleNumber {
			ns[2] = model.BundleNumber{Name: "proof-pass-rate", Value: &one, Reason: "no proof ran"}
			return ns
		}},
		{"neither", "the health number proof-pass-rate, which has no value and no reason", func(ns []model.BundleNumber) []model.BundleNumber {
			ns[2] = model.BundleNumber{Name: "proof-pass-rate"}
			return ns
		}},
		{"a missing name", "health numbers without days-to-active-median", func(ns []model.BundleNumber) []model.BundleNumber {
			return ns[:6]
		}},
		{"none at all", "health numbers without rules-held", func([]model.BundleNumber) []model.BundleNumber { return nil }},
		{"an unknown name", `the health number "coverage", which is none of the seven`, func(ns []model.BundleNumber) []model.BundleNumber {
			return append(ns, model.BundleNumber{Name: "coverage", Value: &one})
		}},
		{"a name twice", "the health number rules-held a second time", func(ns []model.BundleNumber) []model.BundleNumber {
			return append(ns, ns[0])
		}},
		{"a reason nothing gives", `the health number proof-pass-rate, whose reason "no proof has run" is none it has`, func(ns []model.BundleNumber) []model.BundleNumber {
			ns[2] = model.BundleNumber{Name: "proof-pass-rate", Reason: "no proof has run"}
			return ns
		}},
		{"another number's reason", `the health number proof-pass-rate, whose reason "no rule is active" is none it has`, func(ns []model.BundleNumber) []model.BundleNumber {
			ns[2] = model.BundleNumber{Name: "proof-pass-rate", Reason: "no rule is active"}
			return ns
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := termBundle(false)
			b.Health = c.plant(b.Health)
			_, err := contract.BundleDoc(b)
			if r, ok := errors.AsType[*contract.Refused](err); !ok || !strings.Contains(r.Why, c.want) {
				t.Errorf("BundleDoc: %v; want a refusal with %q", err, c.want)
			}
			if out, err := contract.EncodeHealth(b.Health); err == nil || out != nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("EncodeHealth: %d bytes, %v; want an error with %q", len(out), err, c.want)
			}
		})
	}
}

// encoded is a value as a document's bytes.
func encoded(t *testing.T, v canon.Value) []byte {
	t.Helper()
	out, err := canon.Encode(v, canon.Document)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// decoded is the value of a document's bytes.
func decoded(t *testing.T, data []byte) canon.Value {
	t.Helper()
	v, err := canon.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return v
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
