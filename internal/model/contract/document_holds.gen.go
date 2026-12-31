// Written by gragas-generate from internal/host/assets/contract/schema/v3/document-holds.schema.json; edits are lost, so edit the source and run task gen.

package contract

import "github.com/birdtable/gragas/internal/canon"

// HoldsDocument is how far a project holds the rules that apply to it, as the last whole check found it; the document came after v0.2.0, which ships without it.
type HoldsDocument struct {
	// Decides: which contract version's schema reads the document, and whether it is read or ends not ready on a newer major.
	// Since contract 3.0.
	Contract Contract `json:"contract"`
	// Display only.
	// Since contract 3.0.
	// Constraints: at least 1.
	Format int `json:"format"`
	// Decides: whether the counts are of what is there now.
	// Since contract 3.0.
	Pin HoldsDocumentPin `json:"pin"`
	// Decides: whether the counts are of what is there now.
	// Since contract 3.0.
	LockDigest DigestOrEmpty `json:"lock_digest"`
	// each project file the rules were judged by, empty digest for one that is not there.
	// Decides: whether the counts are of what is there now.
	// Since contract 3.0.
	MadeOver []HoldsDocumentMadeOver `json:"made_over"`
	// Display only.
	// Since contract 3.0.
	Holds HoldsDocumentHolds `json:"holds"`
	// the places the project filled, with what it named there.
	// Display only.
	// Since contract 3.0.
	// Absent means [].
	Places []HoldsDocumentPlaces `json:"places,omitempty"`
	// how many of the project's own linter lines no rule of the release explains, in the configs of its root and its packages' folders; null means not counted, since something it counts was not looked at.
	// Display only.
	// Since contract 3.1.
	// Constraints: at least 0.
	OwnUnexplained *int `json:"own_unexplained"`
	// the suppressions the project has, counted by rule at the time of the check, from its source files and ignore files; made_over does not cover the source files; null means not counted, since something it counts was not looked at.
	// Display only.
	// Since contract 3.1.
	Suppressed *[]HoldsDocumentSuppressed `json:"suppressed"`
	// the other rulebooks with rules in force that the check did not judge: a parent's release counts what no nearer layer holds or excludes, an import's what the pinned rulebook neither holds nor excludes in the parts it takes; empty where every rule was judged.
	// Display only.
	// Since contract 3.0.
	Unjudged []HoldsDocumentUnjudged `json:"unjudged"`
	// the rules the project leaves out with no last day, in the whole project or at a path, one row a path; the path is `.` for the whole project.
	// Display only.
	// Since contract 3.2.
	LeftOut []HoldsDocumentLeftOut `json:"left_out"`
	// Display only.
	// Since contract 3.0.
	Waivers []HoldsDocumentWaivers `json:"waivers"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocument.
func (v HoldsDocument) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = v.Contract.ToCanon()
	o["format"] = wholeOf(v.Format)
	o["pin"] = v.Pin.ToCanon()
	o["lock_digest"] = v.LockDigest.ToCanon()
	o["made_over"] = listOf(v.MadeOver, HoldsDocumentMadeOver.ToCanon)
	o["holds"] = v.Holds.ToCanon()
	keep(o, "places", listOf(v.Places, HoldsDocumentPlaces.ToCanon), len(v.Places) > 0)
	o["own_unexplained"] = canon.Null{}
	keepPtr(o, "own_unexplained", v.OwnUnexplained, wholeOf)
	o["suppressed"] = canon.Null{}
	keepPtr(o, "suppressed", v.Suppressed, func(x []HoldsDocumentSuppressed) canon.Value { return listOf(x, HoldsDocumentSuppressed.ToCanon) })
	o["unjudged"] = listOf(v.Unjudged, HoldsDocumentUnjudged.ToCanon)
	o["left_out"] = listOf(v.LeftOut, HoldsDocumentLeftOut.ToCanon)
	o["waivers"] = listOf(v.Waivers, HoldsDocumentWaivers.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocument has no
// field for, under its exact name, is refused.
func (v *HoldsDocument) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocument) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "contract", "format", "pin", "lock_digest", "made_over", "holds", "places", "own_unexplained", "suppressed", "unjudged", "left_out", "waivers")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "contract", &v.Contract, readVia[Contract]),
		field(o, at, "format", &v.Format, readWhole),
		field(o, at, "pin", &v.Pin, readVia[HoldsDocumentPin]),
		field(o, at, "lock_digest", &v.LockDigest, readVia[DigestOrEmpty]),
		field(o, at, "made_over", &v.MadeOver, listRead(readVia[HoldsDocumentMadeOver])),
		field(o, at, "holds", &v.Holds, readVia[HoldsDocumentHolds]),
		field(o, at, "places", &v.Places, listRead(readVia[HoldsDocumentPlaces])),
		field(o, at, "own_unexplained", &v.OwnUnexplained, ptrRead(readWhole)),
		field(o, at, "suppressed", &v.Suppressed, ptrRead(listRead(readVia[HoldsDocumentSuppressed]))),
		field(o, at, "unjudged", &v.Unjudged, listRead(readVia[HoldsDocumentUnjudged])),
		field(o, at, "left_out", &v.LeftOut, listRead(readVia[HoldsDocumentLeftOut])),
		field(o, at, "waivers", &v.Waivers, listRead(readVia[HoldsDocumentWaivers])),
	)
}

// HoldsDocumentPin is has the shape the schema gives it.
type HoldsDocumentPin struct {
	// Decides: whether the counts are of what is there now.
	// Since contract 3.0.
	Rulebook Text `json:"rulebook"`
	// empty where the pin follows a folder and no release.
	// Decides: whether the counts are of what is there now.
	// Since contract 3.0.
	Version TextOrEmpty `json:"version"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentPin.
func (v HoldsDocumentPin) ToCanon() canon.Value {
	o := canon.Object{}
	o["rulebook"] = v.Rulebook.ToCanon()
	o["version"] = v.Version.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentPin has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentPin) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentPin) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rulebook", "version")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rulebook", &v.Rulebook, readVia[Text]),
		field(o, at, "version", &v.Version, readVia[TextOrEmpty]),
	)
}

// HoldsDocumentMadeOver is has the shape the schema gives it.
type HoldsDocumentMadeOver struct {
	// Decides: whether the counts are of what is there now.
	// Since contract 3.0.
	Path Path `json:"path"`
	// Decides: whether the counts are of what is there now.
	// Since contract 3.0.
	Digest DigestOrEmpty `json:"digest"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentMadeOver.
func (v HoldsDocumentMadeOver) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = v.Path.ToCanon()
	o["digest"] = v.Digest.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentMadeOver has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentMadeOver) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentMadeOver) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "path", "digest")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "path", &v.Path, readVia[Path]),
		field(o, at, "digest", &v.Digest, readVia[DigestOrEmpty]),
	)
}

// HoldsDocumentHoldsReaderBy is has the shape the schema gives it.
type HoldsDocumentHoldsReaderBy struct {
	// those no tool can judge.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NoTool int `json:"no_tool"`
	// those with no check yet.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NoCheckYet int `json:"no_check_yet"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentHoldsReaderBy.
func (v HoldsDocumentHoldsReaderBy) ToCanon() canon.Value {
	o := canon.Object{}
	o["no_tool"] = wholeOf(v.NoTool)
	o["no_check_yet"] = wholeOf(v.NoCheckYet)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentHoldsReaderBy has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentHoldsReaderBy) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentHoldsReaderBy) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "no_tool", "no_check_yet")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "no_tool", &v.NoTool, readWhole),
		field(o, at, "no_check_yet", &v.NoCheckYet, readWhole),
	)
}

// HoldsDocumentHoldsOpen is has the shape the schema gives it.
type HoldsDocumentHoldsOpen struct {
	// Display only.
	// Since contract 3.0.
	Rule ProjectRule `json:"rule"`
	// one of gragas's own sentences, never the project's words.
	// Display only.
	// Since contract 3.0.
	Why Text `json:"why"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentHoldsOpen.
func (v HoldsDocumentHoldsOpen) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = v.Rule.ToCanon()
	o["why"] = v.Why.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentHoldsOpen has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentHoldsOpen) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentHoldsOpen) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rule", "why")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rule", &v.Rule, readVia[ProjectRule]),
		field(o, at, "why", &v.Why, readVia[Text]),
	)
}

// HoldsDocumentHoldsRequiredReaderBy is has the shape the schema gives it.
type HoldsDocumentHoldsRequiredReaderBy struct {
	// those no tool can judge.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NoTool int `json:"no_tool"`
	// those with no check yet.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NoCheckYet int `json:"no_check_yet"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentHoldsRequiredReaderBy.
func (v HoldsDocumentHoldsRequiredReaderBy) ToCanon() canon.Value {
	o := canon.Object{}
	o["no_tool"] = wholeOf(v.NoTool)
	o["no_check_yet"] = wholeOf(v.NoCheckYet)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentHoldsRequiredReaderBy has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentHoldsRequiredReaderBy) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentHoldsRequiredReaderBy) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "no_tool", "no_check_yet")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "no_tool", &v.NoTool, readWhole),
		field(o, at, "no_check_yet", &v.NoCheckYet, readWhole),
	)
}

// HoldsDocumentHoldsRequired is has the shape the schema gives it.
type HoldsDocumentHoldsRequired struct {
	// required rules in force that can fail the project.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	CanFail int `json:"can_fail"`
	// required rules with no check.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NoCheck int `json:"no_check"`
	// required rules whose checks only warn.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	OnlyWarns int `json:"only_warns"`
	// required rules no plugin reads.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NoPlugin int `json:"no_plugin"`
	// required rules whose check nothing proves.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NotProven int `json:"not_proven"`
	// required rules a reader judges.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	Reader int `json:"reader"`
	// the rules a reader judges, by whether a tool can; absent where not counted.
	// Display only.
	// Since contract 3.3.
	// Absent means null.
	ReaderBy *HoldsDocumentHoldsRequiredReaderBy `json:"reader_by,omitempty"`
	// required rules the project does not hold.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NotHeld int `json:"not_held"`
	// required rules waived for now.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	Waived int `json:"waived"`
	// required rules that could not be compared.
	// Display only.
	// Since contract 3.3.
	// Constraints: at least 0.
	NotCompared int `json:"not_compared"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentHoldsRequired.
func (v HoldsDocumentHoldsRequired) ToCanon() canon.Value {
	o := canon.Object{}
	o["can_fail"] = wholeOf(v.CanFail)
	o["no_check"] = wholeOf(v.NoCheck)
	o["only_warns"] = wholeOf(v.OnlyWarns)
	o["no_plugin"] = wholeOf(v.NoPlugin)
	o["not_proven"] = wholeOf(v.NotProven)
	o["reader"] = wholeOf(v.Reader)
	keepPtr(o, "reader_by", v.ReaderBy, HoldsDocumentHoldsRequiredReaderBy.ToCanon)
	o["not_held"] = wholeOf(v.NotHeld)
	o["waived"] = wholeOf(v.Waived)
	o["not_compared"] = wholeOf(v.NotCompared)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentHoldsRequired has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentHoldsRequired) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentHoldsRequired) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "can_fail", "no_check", "only_warns", "no_plugin", "not_proven", "reader", "reader_by", "not_held", "waived", "not_compared")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "can_fail", &v.CanFail, readWhole),
		field(o, at, "no_check", &v.NoCheck, readWhole),
		field(o, at, "only_warns", &v.OnlyWarns, readWhole),
		field(o, at, "no_plugin", &v.NoPlugin, readWhole),
		field(o, at, "not_proven", &v.NotProven, readWhole),
		field(o, at, "reader", &v.Reader, readWhole),
		field(o, at, "reader_by", &v.ReaderBy, ptrRead(readVia[HoldsDocumentHoldsRequiredReaderBy])),
		field(o, at, "not_held", &v.NotHeld, readWhole),
		field(o, at, "waived", &v.Waived, readWhole),
		field(o, at, "not_compared", &v.NotCompared, readWhole),
	)
}

// HoldsDocumentHolds is has the shape the schema gives it.
type HoldsDocumentHolds struct {
	// rules a tool holds.
	// Display only.
	// Since contract 3.0.
	// Constraints: at least 0.
	Held int `json:"held"`
	// rules a tool holds only in part.
	// Display only.
	// Since contract 3.0.
	// Constraints: at least 0.
	Half int `json:"half"`
	// rules a reader holds.
	// Display only.
	// Since contract 3.0.
	// Constraints: at least 0.
	Reader int `json:"reader"`
	// the rules a reader judges, by whether a tool can; absent where not counted.
	// Display only.
	// Since contract 3.3.
	// Absent means null.
	ReaderBy *HoldsDocumentHoldsReaderBy `json:"reader_by,omitempty"`
	// Display only.
	// Since contract 3.0.
	Open []HoldsDocumentHoldsOpen `json:"open"`
	// the required rules in force among them, by whether each can fail the project; absent where not counted.
	// Display only.
	// Since contract 3.3.
	// Absent means null.
	Required *HoldsDocumentHoldsRequired `json:"required,omitempty"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentHolds.
func (v HoldsDocumentHolds) ToCanon() canon.Value {
	o := canon.Object{}
	o["held"] = wholeOf(v.Held)
	o["half"] = wholeOf(v.Half)
	o["reader"] = wholeOf(v.Reader)
	keepPtr(o, "reader_by", v.ReaderBy, HoldsDocumentHoldsReaderBy.ToCanon)
	o["open"] = listOf(v.Open, HoldsDocumentHoldsOpen.ToCanon)
	keepPtr(o, "required", v.Required, HoldsDocumentHoldsRequired.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentHolds has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentHolds) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentHolds) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "held", "half", "reader", "reader_by", "open", "required")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "held", &v.Held, readWhole),
		field(o, at, "half", &v.Half, readWhole),
		field(o, at, "reader", &v.Reader, readWhole),
		field(o, at, "reader_by", &v.ReaderBy, ptrRead(readVia[HoldsDocumentHoldsReaderBy])),
		field(o, at, "open", &v.Open, listRead(readVia[HoldsDocumentHoldsOpen])),
		field(o, at, "required", &v.Required, ptrRead(readVia[HoldsDocumentHoldsRequired])),
	)
}

// HoldsDocumentPlaces is has the shape the schema gives it.
type HoldsDocumentPlaces struct {
	// Display only.
	// Since contract 3.0.
	Place Text `json:"place"`
	// Display only.
	// Since contract 3.0.
	Values []Text `json:"values"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentPlaces.
func (v HoldsDocumentPlaces) ToCanon() canon.Value {
	o := canon.Object{}
	o["place"] = v.Place.ToCanon()
	o["values"] = listOf(v.Values, Text.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentPlaces has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentPlaces) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentPlaces) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "place", "values")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "place", &v.Place, readVia[Text]),
		field(o, at, "values", &v.Values, listRead(readVia[Text])),
	)
}

// HoldsDocumentSuppressed is has the shape the schema gives it.
type HoldsDocumentSuppressed struct {
	// Display only.
	// Since contract 3.1.
	Rule ProjectRule `json:"rule"`
	// Display only.
	// Since contract 3.1.
	// Constraints: at least 1.
	Count int `json:"count"`
	// how many of count no live waiver clears.
	// Display only.
	// Since contract 3.1.
	// Constraints: at least 0.
	Uncited int `json:"uncited"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentSuppressed.
func (v HoldsDocumentSuppressed) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = v.Rule.ToCanon()
	o["count"] = wholeOf(v.Count)
	o["uncited"] = wholeOf(v.Uncited)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentSuppressed has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentSuppressed) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentSuppressed) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rule", "count", "uncited")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rule", &v.Rule, readVia[ProjectRule]),
		field(o, at, "count", &v.Count, readWhole),
		field(o, at, "uncited", &v.Uncited, readWhole),
	)
}

// HoldsDocumentUnjudgedAs is has the shape the schema gives it.
type HoldsDocumentUnjudgedAs string

// The values of HoldsDocumentUnjudgedAs.
const (
	HoldsDocumentUnjudgedAsParent HoldsDocumentUnjudgedAs = "parent"
	HoldsDocumentUnjudgedAsImport HoldsDocumentUnjudgedAs = "import"
)

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentUnjudgedAs.
func (v HoldsDocumentUnjudgedAs) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentUnjudgedAs has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentUnjudgedAs) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentUnjudgedAs) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = HoldsDocumentUnjudgedAs(x)
	return err
}

// HoldsDocumentUnjudged is has the shape the schema gives it.
type HoldsDocumentUnjudged struct {
	// Display only.
	// Since contract 3.0.
	Rulebook Text `json:"rulebook"`
	// Display only.
	// Since contract 3.0.
	As HoldsDocumentUnjudgedAs `json:"as"`
	// null means not known, since the release could not be read here.
	// Display only.
	// Since contract 3.0.
	// Constraints: at least 1.
	Rules *int `json:"rules"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentUnjudged.
func (v HoldsDocumentUnjudged) ToCanon() canon.Value {
	o := canon.Object{}
	o["rulebook"] = v.Rulebook.ToCanon()
	o["as"] = v.As.ToCanon()
	o["rules"] = canon.Null{}
	keepPtr(o, "rules", v.Rules, wholeOf)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentUnjudged has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentUnjudged) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentUnjudged) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rulebook", "as", "rules")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rulebook", &v.Rulebook, readVia[Text]),
		field(o, at, "as", &v.As, readVia[HoldsDocumentUnjudgedAs]),
		field(o, at, "rules", &v.Rules, ptrRead(readWhole)),
	)
}

// HoldsDocumentLeftOut is has the shape the schema gives it.
type HoldsDocumentLeftOut struct {
	// Display only.
	// Since contract 3.2.
	Rule ProjectRule `json:"rule"`
	// Display only.
	// Since contract 3.2.
	Path Text `json:"path"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentLeftOut.
func (v HoldsDocumentLeftOut) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = v.Rule.ToCanon()
	o["path"] = v.Path.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentLeftOut has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentLeftOut) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentLeftOut) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rule", "path")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rule", &v.Rule, readVia[ProjectRule]),
		field(o, at, "path", &v.Path, readVia[Text]),
	)
}

// HoldsDocumentWaivers is has the shape the schema gives it.
type HoldsDocumentWaivers struct {
	// Display only.
	// Since contract 3.0.
	Rule ProjectRule `json:"rule"`
	// Display only.
	// Since contract 3.0.
	Path TextOrEmpty `json:"path"`
	// Display only.
	// Since contract 3.0.
	Until Date `json:"until"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote HoldsDocumentWaivers.
func (v HoldsDocumentWaivers) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = v.Rule.ToCanon()
	o["path"] = v.Path.ToCanon()
	o["until"] = v.Until.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member HoldsDocumentWaivers has no
// field for, under its exact name, is refused.
func (v *HoldsDocumentWaivers) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *HoldsDocumentWaivers) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rule", "path", "until")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rule", &v.Rule, readVia[ProjectRule]),
		field(o, at, "path", &v.Path, readVia[TextOrEmpty]),
		field(o, at, "until", &v.Until, readVia[Date]),
	)
}
