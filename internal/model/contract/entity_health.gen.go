// Written by gragas-generate from internal/host/assets/contract/schema/v3/entity-health.schema.json; edits are lost, so edit the source and run task gen.

package contract

import "github.com/birdtable/gragas/internal/canon"

// Health is The seven health numbers of a release (entity, spec 16.1).
type Health struct {
	// Decides: whether a bundle is read: one whose numbers are not the seven, each once, with its value or with a reason of its own, is refused.
	// Since contract 1.0.
	// Constraints: at least 7 items, at most 7 items.
	Numbers []HealthNumbers `json:"numbers"`
	// an overlay carries two sets: its own, and the one resolved over its parent.
	// Decides: whether a release's own health numbers are read: a set that says it is the resolved chain's is refused in their place.
	// Since contract 1.0.
	// Absent means false.
	Resolved bool `json:"resolved,omitempty"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote Health.
func (v Health) ToCanon() canon.Value {
	o := canon.Object{}
	o["numbers"] = listOf(v.Numbers, HealthNumbers.ToCanon)
	keep(o, "resolved", truthOf(v.Resolved), v.Resolved)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member Health has no
// field for, under its exact name, is refused.
func (v *Health) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *Health) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "numbers", "resolved")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "numbers", &v.Numbers, listRead(readVia[HealthNumbers])),
		field(o, at, "resolved", &v.Resolved, readTruth),
	)
}

// HealthNumbersName is has the shape the schema gives it.
type HealthNumbersName string

// The values of HealthNumbersName.
const (
	HealthNumbersNameRulesHeld          HealthNumbersName = "rules-held"
	HealthNumbersNameEntriesExplained   HealthNumbersName = "entries-explained"
	HealthNumbersNameProofPassRate      HealthNumbersName = "proof-pass-rate"
	HealthNumbersNameCompleteness       HealthNumbersName = "completeness"
	HealthNumbersNameReviewCurrency     HealthNumbersName = "review-currency"
	HealthNumbersNameAttentionSize      HealthNumbersName = "attention-size"
	HealthNumbersNameDaysToActiveMedian HealthNumbersName = "days-to-active-median"
)

// ToCanon is v as canon's value tree, as encoding/json wrote HealthNumbersName.
func (v HealthNumbersName) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member HealthNumbersName has no
// field for, under its exact name, is refused.
func (v *HealthNumbersName) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HealthNumbersName) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = HealthNumbersName(x)
	return err
}

// HealthNumbersReason is has the shape the schema gives it.
type HealthNumbersReason string

// The values of HealthNumbersReason.
const (
	HealthNumbersReasonNoRules                                    HealthNumbersReason = "no rules"
	HealthNumbersReasonNoRuleIsActiveOrTrial                      HealthNumbersReason = "no rule is active or trial"
	HealthNumbersReasonTheRulebookHasNoEntries                    HealthNumbersReason = "the rulebook has no entries"
	HealthNumbersReasonNoProofRan                                 HealthNumbersReason = "no proof ran"
	HealthNumbersReasonAProofIsOutOfDate                          HealthNumbersReason = "a proof is out of date"
	HealthNumbersReasonNoRuleIsActive                             HealthNumbersReason = "no rule is active"
	HealthNumbersReasonNoLiveRuleHasAReviewBy                     HealthNumbersReason = "no live rule has a review-by"
	HealthNumbersReasonNoRuleWentFromProposedToActiveInTheHistory HealthNumbersReason = "no rule went from proposed to active in the history"
	HealthNumbersReasonTheParentSReleaseHoldsNoHistory            HealthNumbersReason = "the parent's release holds no history"
)

// ToCanon is v as canon's value tree, as encoding/json wrote HealthNumbersReason.
func (v HealthNumbersReason) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member HealthNumbersReason has no
// field for, under its exact name, is refused.
func (v *HealthNumbersReason) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HealthNumbersReason) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = HealthNumbersReason(x)
	return err
}

// HealthNumbers is has the shape the schema gives it.
type HealthNumbers struct {
	// Decides: whether a bundle is read: one whose numbers are not the seven, each once, with its value or with a reason of its own, is refused.
	// Since contract 1.0.
	Name HealthNumbersName `json:"name"`
	// absent, or null, for a number that cannot be established, which then has a reason.
	// Decides: whether a bundle is read: one whose numbers are not the seven, each once, with its value or with a reason of its own, is refused.
	// Since contract 1.0.
	// Absent means null.
	Value *float64 `json:"value,omitempty"`
	// why the number has no value.
	// Decides: whether a bundle is read: one whose numbers are not the seven, each once, with its value or with a reason of its own, is refused.
	// Since contract 2.0.
	// Absent means null.
	Reason *HealthNumbersReason `json:"reason,omitempty"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HealthNumbers.
func (v HealthNumbers) ToCanon() canon.Value {
	o := canon.Object{}
	o["name"] = v.Name.ToCanon()
	keepPtr(o, "value", v.Value, numberOf)
	keepPtr(o, "reason", v.Reason, HealthNumbersReason.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HealthNumbers has no
// field for, under its exact name, is refused.
func (v *HealthNumbers) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HealthNumbers) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "name", "value", "reason")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "name", &v.Name, readVia[HealthNumbersName]),
		field(o, at, "value", &v.Value, ptrRead(readNumber)),
		field(o, at, "reason", &v.Reason, ptrRead(readVia[HealthNumbersReason])),
	)
}
