// Written by gragas-generate from internal/host/assets/contract/schema/v3/document-rules.schema.json; edits are lost, so edit the source and run task gen.

package contract

import "github.com/birdtable/gragas/internal/canon"

// RulesDocument is each rule of the pinned release once with how this project holds it, as gragas check --list writes it.
type RulesDocument struct {
	// Decides: which contract version's schema reads the document, and whether it is read or ends not ready on a newer major.
	// Since contract 3.3.
	Contract Contract `json:"contract"`
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Pin RulesDocumentPin `json:"pin"`
	// what the list is narrowed to; null for the whole list.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Since *RulesDocumentSince `json:"since"`
	// the rules, by id; with a ref, those that stand otherwise than at it, the gone ones among them.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Rules []RulesDocumentRules `json:"rules"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocument.
func (v RulesDocument) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = v.Contract.ToCanon()
	o["pin"] = v.Pin.ToCanon()
	o["since"] = canon.Null{}
	keepPtr(o, "since", v.Since, RulesDocumentSince.ToCanon)
	o["rules"] = listOf(v.Rules, RulesDocumentRules.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocument has no
// field for, under its exact name, is refused.
func (v *RulesDocument) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocument) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "contract", "pin", "since", "rules")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "contract", &v.Contract, readVia[Contract]),
		field(o, at, "pin", &v.Pin, readVia[RulesDocumentPin]),
		field(o, at, "since", &v.Since, ptrRead(readVia[RulesDocumentSince])),
		field(o, at, "rules", &v.Rules, listRead(readVia[RulesDocumentRules])),
	)
}

// RulesDocumentPin is has the shape the schema gives it.
type RulesDocumentPin struct {
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Rulebook Text `json:"rulebook"`
	// empty where the pin follows a folder and no release.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Version TextOrEmpty `json:"version"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentPin.
func (v RulesDocumentPin) ToCanon() canon.Value {
	o := canon.Object{}
	o["rulebook"] = v.Rulebook.ToCanon()
	o["version"] = v.Version.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentPin has no
// field for, under its exact name, is refused.
func (v *RulesDocumentPin) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentPin) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rulebook", "version")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rulebook", &v.Rulebook, readVia[Text]),
		field(o, at, "version", &v.Version, readVia[TextOrEmpty]),
	)
}

// RulesDocumentSince is has the shape the schema gives it.
type RulesDocumentSince struct {
	// the git ref as --since names it.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Ref Text `json:"ref"`
	// the full name of the commit the ref stood for.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Commit Text `json:"commit"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentSince.
func (v RulesDocumentSince) ToCanon() canon.Value {
	o := canon.Object{}
	o["ref"] = v.Ref.ToCanon()
	o["commit"] = v.Commit.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentSince has no
// field for, under its exact name, is refused.
func (v *RulesDocumentSince) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentSince) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "ref", "commit")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "ref", &v.Ref, readVia[Text]),
		field(o, at, "commit", &v.Commit, readVia[Text]),
	)
}

// RulesDocumentRulesState is has the shape the schema gives it.
type RulesDocumentRulesState string

// The values of RulesDocumentRulesState.
const (
	RulesDocumentRulesStateChecked    RulesDocumentRulesState = "checked"
	RulesDocumentRulesStateRecorded   RulesDocumentRulesState = "recorded"
	RulesDocumentRulesStateTextOnly   RulesDocumentRulesState = "text_only"
	RulesDocumentRulesStateNotChecked RulesDocumentRulesState = "not_checked"
	RulesDocumentRulesStateWaiting    RulesDocumentRulesState = "waiting"
	RulesDocumentRulesStateLeftOut    RulesDocumentRulesState = "left_out"
	RulesDocumentRulesStateNotTaken   RulesDocumentRulesState = "not_taken"
	RulesDocumentRulesStateGone       RulesDocumentRulesState = "gone"
	RulesDocumentRulesStateUnknown    RulesDocumentRulesState = "unknown"
)

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentRulesState.
func (v RulesDocumentRulesState) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentRulesState has no
// field for, under its exact name, is refused.
func (v *RulesDocumentRulesState) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentRulesState) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = RulesDocumentRulesState(x)
	return err
}

// RulesDocumentRulesDifferencesKind is how the project differs: left_out with no last day, waived until a day, own_line, a line of its own linter file that gives the rule something else than the release does, claimed, a line of its pin that names a rule of a tool gragas does not run, proven, a claimed line whose command proved the rule on this machine; neither holds anything, or changed, a line of the pin's change that gives it another value or the project's own words.
type RulesDocumentRulesDifferencesKind string

// The values of RulesDocumentRulesDifferencesKind.
const (
	RulesDocumentRulesDifferencesKindLeftOut RulesDocumentRulesDifferencesKind = "left_out"
	RulesDocumentRulesDifferencesKindWaived  RulesDocumentRulesDifferencesKind = "waived"
	RulesDocumentRulesDifferencesKindOwnLine RulesDocumentRulesDifferencesKind = "own_line"
	RulesDocumentRulesDifferencesKindClaimed RulesDocumentRulesDifferencesKind = "claimed"
	RulesDocumentRulesDifferencesKindProven  RulesDocumentRulesDifferencesKind = "proven"
	RulesDocumentRulesDifferencesKindChanged RulesDocumentRulesDifferencesKind = "changed"
)

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentRulesDifferencesKind.
func (v RulesDocumentRulesDifferencesKind) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentRulesDifferencesKind has no
// field for, under its exact name, is refused.
func (v *RulesDocumentRulesDifferencesKind) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentRulesDifferencesKind) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = RulesDocumentRulesDifferencesKind(x)
	return err
}

// RulesDocumentRulesDifferences is has the shape the schema gives it.
type RulesDocumentRulesDifferences struct {
	// how the project differs: left_out with no last day, waived until a day, own_line, a line of its own linter file that gives the rule something else than the release does, claimed, a line of its pin that names a rule of a tool gragas does not run, proven, a claimed line whose command proved the rule on this machine; neither holds anything, or changed, a line of the pin's change that gives it another value or the project's own words.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Kind RulesDocumentRulesDifferencesKind `json:"kind"`
	// the folder it covers, . the whole project, or for an own line the file it stands in.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Path Text `json:"path"`
	// empty where nobody wrote one.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Reason TextOrEmpty `json:"reason"`
	// empty where nobody is named.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Owner TextOrEmpty `json:"owner"`
	// empty where nobody is named.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	ApprovedBy TextOrEmpty `json:"approved_by"`
	// the last day it stands, empty where it has none.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Until TextOrEmpty `json:"until"`
	// what a line of change gives the rule, in words, or of claimed and proven the tool and its rule that a claim names; absent for the other kinds.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	// Absent means "".
	Value TextOrEmpty `json:"value,omitempty"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentRulesDifferences.
func (v RulesDocumentRulesDifferences) ToCanon() canon.Value {
	o := canon.Object{}
	o["kind"] = v.Kind.ToCanon()
	o["path"] = v.Path.ToCanon()
	o["reason"] = v.Reason.ToCanon()
	o["owner"] = v.Owner.ToCanon()
	o["approved_by"] = v.ApprovedBy.ToCanon()
	o["until"] = v.Until.ToCanon()
	keep(o, "value", v.Value.ToCanon(), v.Value != "")
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentRulesDifferences has no
// field for, under its exact name, is refused.
func (v *RulesDocumentRulesDifferences) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentRulesDifferences) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "kind", "path", "reason", "owner", "approved_by", "until", "value")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "kind", &v.Kind, readVia[RulesDocumentRulesDifferencesKind]),
		field(o, at, "path", &v.Path, readVia[Text]),
		field(o, at, "reason", &v.Reason, readVia[TextOrEmpty]),
		field(o, at, "owner", &v.Owner, readVia[TextOrEmpty]),
		field(o, at, "approved_by", &v.ApprovedBy, readVia[TextOrEmpty]),
		field(o, at, "until", &v.Until, readVia[TextOrEmpty]),
		field(o, at, "value", &v.Value, readVia[TextOrEmpty]),
	)
}

// RulesDocumentRulesWasTaken is has the shape the schema gives it.
type RulesDocumentRulesWasTaken string

// The values of RulesDocumentRulesWasTaken.
const (
	RulesDocumentRulesWasTakenYes      RulesDocumentRulesWasTaken = "yes"
	RulesDocumentRulesWasTakenLeftOut  RulesDocumentRulesWasTaken = "left_out"
	RulesDocumentRulesWasTakenNotTaken RulesDocumentRulesWasTaken = "not_taken"
)

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentRulesWasTaken.
func (v RulesDocumentRulesWasTaken) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentRulesWasTaken has no
// field for, under its exact name, is refused.
func (v *RulesDocumentRulesWasTaken) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentRulesWasTaken) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = RulesDocumentRulesWasTaken(x)
	return err
}

// RulesDocumentRulesWasDifferencesKind is how the project differs: left_out with no last day, waived until a day, claimed, or changed by a line of the pin's change; own lines are not told under was.
type RulesDocumentRulesWasDifferencesKind string

// The values of RulesDocumentRulesWasDifferencesKind.
const (
	RulesDocumentRulesWasDifferencesKindLeftOut RulesDocumentRulesWasDifferencesKind = "left_out"
	RulesDocumentRulesWasDifferencesKindWaived  RulesDocumentRulesWasDifferencesKind = "waived"
	RulesDocumentRulesWasDifferencesKindClaimed RulesDocumentRulesWasDifferencesKind = "claimed"
	RulesDocumentRulesWasDifferencesKindChanged RulesDocumentRulesWasDifferencesKind = "changed"
)

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentRulesWasDifferencesKind.
func (v RulesDocumentRulesWasDifferencesKind) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentRulesWasDifferencesKind has no
// field for, under its exact name, is refused.
func (v *RulesDocumentRulesWasDifferencesKind) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentRulesWasDifferencesKind) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = RulesDocumentRulesWasDifferencesKind(x)
	return err
}

// RulesDocumentRulesWasDifferences is has the shape the schema gives it.
type RulesDocumentRulesWasDifferences struct {
	// how the project differs: left_out with no last day, waived until a day, claimed, or changed by a line of the pin's change; own lines are not told under was.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Kind RulesDocumentRulesWasDifferencesKind `json:"kind"`
	// the folder it covers, . the whole project.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Path Text `json:"path"`
	// empty where nobody wrote one.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Reason TextOrEmpty `json:"reason"`
	// empty where nobody is named.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Owner TextOrEmpty `json:"owner"`
	// empty where nobody is named.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	ApprovedBy TextOrEmpty `json:"approved_by"`
	// the last day it stands, empty where it has none.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Until TextOrEmpty `json:"until"`
	// what a line of change gives the rule, in words, or of claimed and proven the tool and its rule that a claim names; absent for the other kinds.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	// Absent means "".
	Value TextOrEmpty `json:"value,omitempty"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentRulesWasDifferences.
func (v RulesDocumentRulesWasDifferences) ToCanon() canon.Value {
	o := canon.Object{}
	o["kind"] = v.Kind.ToCanon()
	o["path"] = v.Path.ToCanon()
	o["reason"] = v.Reason.ToCanon()
	o["owner"] = v.Owner.ToCanon()
	o["approved_by"] = v.ApprovedBy.ToCanon()
	o["until"] = v.Until.ToCanon()
	keep(o, "value", v.Value.ToCanon(), v.Value != "")
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentRulesWasDifferences has no
// field for, under its exact name, is refused.
func (v *RulesDocumentRulesWasDifferences) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentRulesWasDifferences) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "kind", "path", "reason", "owner", "approved_by", "until", "value")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "kind", &v.Kind, readVia[RulesDocumentRulesWasDifferencesKind]),
		field(o, at, "path", &v.Path, readVia[Text]),
		field(o, at, "reason", &v.Reason, readVia[TextOrEmpty]),
		field(o, at, "owner", &v.Owner, readVia[TextOrEmpty]),
		field(o, at, "approved_by", &v.ApprovedBy, readVia[TextOrEmpty]),
		field(o, at, "until", &v.Until, readVia[TextOrEmpty]),
		field(o, at, "value", &v.Value, readVia[TextOrEmpty]),
	)
}

// RulesDocumentRulesWas is has the shape the schema gives it.
type RulesDocumentRulesWas struct {
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Taken RulesDocumentRulesWasTaken `json:"taken"`
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Strength Strength `json:"strength"`
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Status Status `json:"status"`
	// the pin's lines about the rule at the ref; --since compares those alone, not the linter files of the project.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Differences []RulesDocumentRulesWasDifferences `json:"differences"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentRulesWas.
func (v RulesDocumentRulesWas) ToCanon() canon.Value {
	o := canon.Object{}
	o["taken"] = v.Taken.ToCanon()
	o["strength"] = v.Strength.ToCanon()
	o["status"] = v.Status.ToCanon()
	o["differences"] = listOf(v.Differences, RulesDocumentRulesWasDifferences.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentRulesWas has no
// field for, under its exact name, is refused.
func (v *RulesDocumentRulesWas) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentRulesWas) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "taken", "strength", "status", "differences")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "taken", &v.Taken, readVia[RulesDocumentRulesWasTaken]),
		field(o, at, "strength", &v.Strength, readVia[Strength]),
		field(o, at, "status", &v.Status, readVia[Status]),
		field(o, at, "differences", &v.Differences, listRead(readVia[RulesDocumentRulesWasDifferences])),
	)
}

// RulesDocumentRules is has the shape the schema gives it.
type RulesDocumentRules struct {
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Rule ProjectRule `json:"rule"`
	// the rulebook the rule is taken from; a rule of a parent rulebook is named as the pinned rulebook's.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	From Text `json:"from"`
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Strength Strength `json:"strength"`
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Status Status `json:"status"`
	// how the rule is checked here; absent or null for a rule of a taken part that applies to no folder, listed because it stands otherwise than at the ref; unknown, with --since alone, for a rule that is taken where a tool could not be asked; left_out and not_taken are said also then, and the project's own lines are not in the list.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	// Absent means null.
	State *RulesDocumentRulesState `json:"state,omitempty"`
	// the checks that hold it miss a part of it.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Partial bool `json:"partial"`
	// for a rule that is text_only or not_checked, one of gragas's own sentences; for a waiting rule the ids of the places it waits for; else empty.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Why TextOrEmpty `json:"why"`
	// why no tool can judge the rule, as its rulebook says it; absent where it does not say.
	// Decides: which rules a check is still to be built for.
	// Since contract 3.3.
	// Absent means "".
	NoTool TextOrEmpty `json:"no_tool,omitempty"`
	// the project's own lines about the rule.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	Differences []RulesDocumentRulesDifferences `json:"differences"`
	// how the rule stood by the files of the ref: in every row with --since, null there for a new rule, which the release of the ref has not; in no row without --since. A change to a tool's own config alone is not listed.
	// Decides: which rules a person or an agent works on next.
	// Since contract 3.3.
	// Absent means null.
	Was *RulesDocumentRulesWas `json:"was,omitempty"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RulesDocumentRules.
func (v RulesDocumentRules) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = v.Rule.ToCanon()
	o["from"] = v.From.ToCanon()
	o["strength"] = v.Strength.ToCanon()
	o["status"] = v.Status.ToCanon()
	keepPtr(o, "state", v.State, RulesDocumentRulesState.ToCanon)
	o["partial"] = truthOf(v.Partial)
	o["why"] = v.Why.ToCanon()
	keep(o, "no_tool", v.NoTool.ToCanon(), v.NoTool != "")
	o["differences"] = listOf(v.Differences, RulesDocumentRulesDifferences.ToCanon)
	keepPtr(o, "was", v.Was, RulesDocumentRulesWas.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RulesDocumentRules has no
// field for, under its exact name, is refused.
func (v *RulesDocumentRules) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RulesDocumentRules) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rule", "from", "strength", "status", "state", "partial", "why", "no_tool", "differences", "was")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rule", &v.Rule, readVia[ProjectRule]),
		field(o, at, "from", &v.From, readVia[Text]),
		field(o, at, "strength", &v.Strength, readVia[Strength]),
		field(o, at, "status", &v.Status, readVia[Status]),
		field(o, at, "state", &v.State, ptrRead(readVia[RulesDocumentRulesState])),
		field(o, at, "partial", &v.Partial, readTruth),
		field(o, at, "why", &v.Why, readVia[TextOrEmpty]),
		field(o, at, "no_tool", &v.NoTool, readVia[TextOrEmpty]),
		field(o, at, "differences", &v.Differences, listRead(readVia[RulesDocumentRulesDifferences])),
		field(o, at, "was", &v.Was, ptrRead(readVia[RulesDocumentRulesWas])),
	)
}
