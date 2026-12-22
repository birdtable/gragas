// Written by gragas-generate from internal/host/assets/contract/schema/v2/document-trials.schema.json; edits are lost, so edit the source and run task gen.

package contract

import "github.com/birdtable/gragas/internal/canon"

// TrialsDocument is The rules on trial, release by release (document).
type TrialsDocument struct {
	// Decides: which contract version's schema reads the document, and whether it is read or ends not ready on a newer major.
	// Since contract 2.1.
	Contract Contract `json:"contract"`
	// each rule a release shipped on trial, sorted by rule and then release, those of earlier releases carried forward.
	// Decides: which rules were on trial in which releases.
	// Since contract 2.1.
	Trials []TrialsDocumentTrials `json:"trials"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote TrialsDocument.
func (v TrialsDocument) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = v.Contract.ToCanon()
	o["trials"] = listOf(v.Trials, TrialsDocumentTrials.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member TrialsDocument has no
// field for, under its exact name, is refused.
func (v *TrialsDocument) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *TrialsDocument) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "contract", "trials")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "contract", &v.Contract, readVia[Contract]),
		field(o, at, "trials", &v.Trials, listRead(readVia[TrialsDocumentTrials])),
	)
}

// TrialsDocumentTrials is has the shape the schema gives it.
type TrialsDocumentTrials struct {
	// Display only.
	// Since contract 2.1.
	RuleID ID `json:"rule_id"`
	// Display only.
	// Since contract 2.1.
	Release Semver `json:"release"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote TrialsDocumentTrials.
func (v TrialsDocumentTrials) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule_id"] = v.RuleID.ToCanon()
	o["release"] = v.Release.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member TrialsDocumentTrials has no
// field for, under its exact name, is refused.
func (v *TrialsDocumentTrials) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *TrialsDocumentTrials) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rule_id", "release")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rule_id", &v.RuleID, readVia[ID]),
		field(o, at, "release", &v.Release, readVia[Semver]),
	)
}
