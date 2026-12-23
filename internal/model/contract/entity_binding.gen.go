// Written by gragas-generate from internal/host/assets/contract/schema/v2/entity-binding.schema.json; edits are lost, so edit the source and run task gen.

package contract

import "github.com/birdtable/gragas/internal/canon"

// Binding is Binding of a rule to a tool key (entity, spec 16.1).
type Binding struct {
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	Rule ID `json:"rule"`
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	Tool Text `json:"tool"`
	// the tool's key the binding sets; at rung 6 the review question the reviewer must answer (S51).
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	Key Text `json:"key"`
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	TargetType TargetType `json:"target_type"`
	// the value the binding gives the key; at rung 6 text that says when the review question applies (S51).
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	// Absent means null.
	Value canon.Value `json:"value,omitempty"`
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	// Absent means {}.
	Options canon.Object `json:"options,omitempty"`
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	Severity BindingSeverity `json:"severity"`
	// why the entry is switched off: set at severity off, null at any other.
	// Display only.
	// Since contract 1.0.
	// Absent means null.
	Reason *Text `json:"reason,omitempty"`
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	Rung Rung `json:"rung"`
	// Decides: what an overlay's or an importer's binding is held to, S70.
	// Since contract 1.0.
	RunPoint RunPoint `json:"run_point"`
	// Display only.
	// Since contract 1.0.
	// Absent means "".
	Remedy TextOrEmpty `json:"remedy,omitempty"`
	// Display only.
	// Since contract 1.0.
	// Absent means null.
	// Constraints: at least 1.
	Pair *int `json:"pair,omitempty"`
	// why the binding has no pair to prove it, in words; a binding that states one names no pair.
	// Decides: whether a binding with no pair is counted as a finding.
	// Since contract 2.1.
	// Absent means null.
	NoPair *Text `json:"no_pair,omitempty"`
	// relative to the fixture the pair is run in, with slashes.
	// Display only.
	// Since contract 1.0.
	// Absent means "".
	PairPath PathOrEmpty `json:"pair_path,omitempty"`
	// the path the bad side of the pair stands at, where it is not pair_path; empty: both sides stand at pair_path.
	// Display only.
	// Since contract 2.1.
	// Absent means "".
	PairPathBad PathOrEmpty `json:"pair_path_bad,omitempty"`
	// Display only.
	// Since contract 1.0.
	// Absent means null.
	Proof *ProofResult `json:"proof,omitempty"`
	// Display only.
	// Since contract 1.0.
	// Absent means null.
	Tightens *ID `json:"tightens,omitempty"`
	// the name of the rulebook's checker-code declaration the binding's entry comes from; null for a tool's own entry.
	// Display only.
	// Since contract 1.0.
	// Absent means null.
	Checker *Slug `json:"checker,omitempty"`
	// the rule itself gives what the entry bans to one place, which a project may name; null for a ban that holds everywhere.
	// Decides: which place a project may take the entry's ban off.
	// Since contract 2.6.
	// Absent means null.
	Owner *BindingOwner `json:"owner,omitempty"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote Binding.
func (v Binding) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = v.Rule.ToCanon()
	o["tool"] = v.Tool.ToCanon()
	o["key"] = v.Key.ToCanon()
	o["target_type"] = v.TargetType.ToCanon()
	keepValue(o, "value", v.Value)
	keep(o, "options", objectOf(v.Options), len(v.Options) > 0)
	o["severity"] = v.Severity.ToCanon()
	keepPtr(o, "reason", v.Reason, Text.ToCanon)
	o["rung"] = v.Rung.ToCanon()
	o["run_point"] = v.RunPoint.ToCanon()
	keep(o, "remedy", v.Remedy.ToCanon(), v.Remedy != "")
	keepPtr(o, "pair", v.Pair, wholeOf)
	keepPtr(o, "no_pair", v.NoPair, Text.ToCanon)
	keep(o, "pair_path", v.PairPath.ToCanon(), v.PairPath != "")
	keep(o, "pair_path_bad", v.PairPathBad.ToCanon(), v.PairPathBad != "")
	keepPtr(o, "proof", v.Proof, ProofResult.ToCanon)
	keepPtr(o, "tightens", v.Tightens, ID.ToCanon)
	keepPtr(o, "checker", v.Checker, Slug.ToCanon)
	keepPtr(o, "owner", v.Owner, BindingOwner.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member Binding has no
// field for, under its exact name, is refused.
func (v *Binding) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *Binding) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rule", "tool", "key", "target_type", "value", "options", "severity", "reason", "rung", "run_point", "remedy", "pair", "no_pair", "pair_path", "pair_path_bad", "proof", "tightens", "checker", "owner")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rule", &v.Rule, readVia[ID]),
		field(o, at, "tool", &v.Tool, readVia[Text]),
		field(o, at, "key", &v.Key, readVia[Text]),
		field(o, at, "target_type", &v.TargetType, readVia[TargetType]),
		field(o, at, "value", &v.Value, readValue),
		field(o, at, "options", &v.Options, readObject),
		field(o, at, "severity", &v.Severity, readVia[BindingSeverity]),
		field(o, at, "reason", &v.Reason, ptrRead(readVia[Text])),
		field(o, at, "rung", &v.Rung, readVia[Rung]),
		field(o, at, "run_point", &v.RunPoint, readVia[RunPoint]),
		field(o, at, "remedy", &v.Remedy, readVia[TextOrEmpty]),
		field(o, at, "pair", &v.Pair, ptrRead(readWhole)),
		field(o, at, "no_pair", &v.NoPair, ptrRead(readVia[Text])),
		field(o, at, "pair_path", &v.PairPath, readVia[PathOrEmpty]),
		field(o, at, "pair_path_bad", &v.PairPathBad, readVia[PathOrEmpty]),
		field(o, at, "proof", &v.Proof, ptrRead(readVia[ProofResult])),
		field(o, at, "tightens", &v.Tightens, ptrRead(readVia[ID])),
		field(o, at, "checker", &v.Checker, ptrRead(readVia[Slug])),
		field(o, at, "owner", &v.Owner, ptrRead(readVia[BindingOwner])),
	)
}

// BindingOwnerPlace is has the shape the schema gives it.
type BindingOwnerPlace string

// The values of BindingOwnerPlace.
const (
	BindingOwnerPlaceFile   BindingOwnerPlace = "file"
	BindingOwnerPlaceFolder BindingOwnerPlace = "folder"
)

// ToCanon is v as canon's value tree, as encoding/json wrote BindingOwnerPlace.
func (v BindingOwnerPlace) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member BindingOwnerPlace has no
// field for, under its exact name, is refused.
func (v *BindingOwnerPlace) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *BindingOwnerPlace) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = BindingOwnerPlace(x)
	return err
}

// BindingOwnerPer is has the shape the schema gives it.
type BindingOwnerPer string

// The values of BindingOwnerPer.
const (
	BindingOwnerPerRepository BindingOwnerPer = "repository"
)

// ToCanon is v as canon's value tree, as encoding/json wrote BindingOwnerPer.
func (v BindingOwnerPer) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member BindingOwnerPer has no
// field for, under its exact name, is refused.
func (v *BindingOwnerPer) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *BindingOwnerPer) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = BindingOwnerPer(x)
	return err
}

// BindingOwner is has the shape the schema gives it.
type BindingOwner struct {
	// Display only.
	// Since contract 2.6.
	What Text `json:"what"`
	// Decides: whether a project may name a folder.
	// Since contract 2.6.
	// Absent means "file".
	Place *BindingOwnerPlace `json:"place,omitempty"`
	// Decides: how many places a project may name.
	// Since contract 2.6.
	// Absent means "repository".
	Per *BindingOwnerPer `json:"per,omitempty"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote BindingOwner.
func (v BindingOwner) ToCanon() canon.Value {
	o := canon.Object{}
	o["what"] = v.What.ToCanon()
	keepPtr(o, "place", v.Place, BindingOwnerPlace.ToCanon)
	keepPtr(o, "per", v.Per, BindingOwnerPer.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member BindingOwner has no
// field for, under its exact name, is refused.
func (v *BindingOwner) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *BindingOwner) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "what", "place", "per")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "what", &v.What, readVia[Text]),
		field(o, at, "place", &v.Place, ptrRead(readVia[BindingOwnerPlace])),
		field(o, at, "per", &v.Per, ptrRead(readVia[BindingOwnerPer])),
	)
}
