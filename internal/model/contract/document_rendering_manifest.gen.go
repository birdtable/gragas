// Written by gragas-generate from internal/host/assets/contract/schema/v2/document-rendering-manifest.schema.json; edits are lost, so edit the source and run task gen.

package contract

import "github.com/birdtable/gragas/internal/canon"

// RenderingManifestDocument is the files a docs export wrote into one folder; the document came after v0.2.0, which ships without it.
type RenderingManifestDocument struct {
	// Decides: which contract version's schema reads the document, and whether it is read or ends not ready on a newer major.
	// Since contract 2.0.
	Contract Contract `json:"contract"`
	// the docs profile the files were written for.
	// Decides: whether a second export may write into the folder.
	// Since contract 2.0.
	Profile Slug `json:"profile"`
	// the sets of omitted fields a yes accepted, with who and when.
	// Display only.
	// Since contract 2.0.
	Accepted []RenderingManifestDocumentAccepted `json:"accepted"`
	// Display only.
	// Since contract 2.0.
	Renderings []RenderingManifestDocumentRenderings `json:"renderings"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RenderingManifestDocument.
func (v RenderingManifestDocument) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = v.Contract.ToCanon()
	o["profile"] = v.Profile.ToCanon()
	o["accepted"] = listOf(v.Accepted, RenderingManifestDocumentAccepted.ToCanon)
	o["renderings"] = listOf(v.Renderings, RenderingManifestDocumentRenderings.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RenderingManifestDocument has no
// field for, under its exact name, is refused.
func (v *RenderingManifestDocument) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RenderingManifestDocument) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "contract", "profile", "accepted", "renderings")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "contract", &v.Contract, readVia[Contract]),
		field(o, at, "profile", &v.Profile, readVia[Slug]),
		field(o, at, "accepted", &v.Accepted, listRead(readVia[RenderingManifestDocumentAccepted])),
		field(o, at, "renderings", &v.Renderings, listRead(readVia[RenderingManifestDocumentRenderings])),
	)
}

// RenderingManifestDocumentAccepted is has the shape the schema gives it.
type RenderingManifestDocumentAccepted struct {
	// the omitted fields that were accepted, in order.
	// Display only.
	// Since contract 2.0.
	// Constraints: at least 1 items.
	Fields []Text `json:"fields"`
	// the digest of that set of fields.
	// Decides: whether the entry is the one a yes recorded.
	// Since contract 2.0.
	Set Digest `json:"set"`
	// who the yes is recorded under, as its history line names it.
	// Display only.
	// Since contract 2.0.
	Who Text `json:"who"`
	// when the plan was made.
	// Display only.
	// Since contract 2.0.
	When Timestamp `json:"when"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RenderingManifestDocumentAccepted.
func (v RenderingManifestDocumentAccepted) ToCanon() canon.Value {
	o := canon.Object{}
	o["fields"] = listOf(v.Fields, Text.ToCanon)
	o["set"] = v.Set.ToCanon()
	o["who"] = v.Who.ToCanon()
	o["when"] = v.When.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RenderingManifestDocumentAccepted has no
// field for, under its exact name, is refused.
func (v *RenderingManifestDocumentAccepted) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RenderingManifestDocumentAccepted) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "fields", "set", "who", "when")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "fields", &v.Fields, listRead(readVia[Text])),
		field(o, at, "set", &v.Set, readVia[Digest]),
		field(o, at, "who", &v.Who, readVia[Text]),
		field(o, at, "when", &v.When, readVia[Timestamp]),
	)
}

// RenderingManifestDocumentRenderingsRules is has the shape the schema gives it.
type RenderingManifestDocumentRenderingsRules struct {
	// Display only.
	// Since contract 2.0.
	Rule ID `json:"rule"`
	// Display only.
	// Since contract 2.0.
	Standing Standing `json:"standing"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RenderingManifestDocumentRenderingsRules.
func (v RenderingManifestDocumentRenderingsRules) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = v.Rule.ToCanon()
	o["standing"] = v.Standing.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RenderingManifestDocumentRenderingsRules has no
// field for, under its exact name, is refused.
func (v *RenderingManifestDocumentRenderingsRules) FromCanon(c canon.Value) error {
	return v.fromAt(c, "")
}

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RenderingManifestDocumentRenderingsRules) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "rule", "standing")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "rule", &v.Rule, readVia[ID]),
		field(o, at, "standing", &v.Standing, readVia[Standing]),
	)
}

// RenderingManifestDocumentRenderingsAttributionKind is has the shape the schema gives it.
type RenderingManifestDocumentRenderingsAttributionKind string

// The values of RenderingManifestDocumentRenderingsAttributionKind.
const (
	RenderingManifestDocumentRenderingsAttributionKindRules       RenderingManifestDocumentRenderingsAttributionKind = "rules"
	RenderingManifestDocumentRenderingsAttributionKindPresets     RenderingManifestDocumentRenderingsAttributionKind = "presets"
	RenderingManifestDocumentRenderingsAttributionKindCheckerCode RenderingManifestDocumentRenderingsAttributionKind = "checker_code"
)

// ToCanon is v as canon's value tree, as encoding/json wrote RenderingManifestDocumentRenderingsAttributionKind.
func (v RenderingManifestDocumentRenderingsAttributionKind) ToCanon() canon.Value {
	return textOf(string(v))
}

// FromCanon reads c, a value canon decoded, into v: a member RenderingManifestDocumentRenderingsAttributionKind has no
// field for, under its exact name, is refused.
func (v *RenderingManifestDocumentRenderingsAttributionKind) FromCanon(c canon.Value) error {
	return v.fromAt(c, "")
}

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RenderingManifestDocumentRenderingsAttributionKind) fromAt(c canon.Value, at string) error {
	x, err := readText(c, at)
	*v = RenderingManifestDocumentRenderingsAttributionKind(x)
	return err
}

// RenderingManifestDocumentRenderingsAttribution is has the shape the schema gives it.
type RenderingManifestDocumentRenderingsAttribution struct {
	// Display only.
	// Since contract 2.0.
	Kind RenderingManifestDocumentRenderingsAttributionKind `json:"kind"`
	// Display only.
	// Since contract 2.0.
	Licence Text `json:"licence"`
	// Display only.
	// Since contract 2.0.
	Text Text `json:"text"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RenderingManifestDocumentRenderingsAttribution.
func (v RenderingManifestDocumentRenderingsAttribution) ToCanon() canon.Value {
	o := canon.Object{}
	o["kind"] = v.Kind.ToCanon()
	o["licence"] = v.Licence.ToCanon()
	o["text"] = v.Text.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RenderingManifestDocumentRenderingsAttribution has no
// field for, under its exact name, is refused.
func (v *RenderingManifestDocumentRenderingsAttribution) FromCanon(c canon.Value) error {
	return v.fromAt(c, "")
}

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RenderingManifestDocumentRenderingsAttribution) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "kind", "licence", "text")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "kind", &v.Kind, readVia[RenderingManifestDocumentRenderingsAttributionKind]),
		field(o, at, "licence", &v.Licence, readVia[Text]),
		field(o, at, "text", &v.Text, readVia[Text]),
	)
}

// RenderingManifestDocumentRenderings is has the shape the schema gives it.
type RenderingManifestDocumentRenderings struct {
	// relative to the manifest's folder, with forward slashes.
	// Decides: which file a re-read opens.
	// Since contract 2.0.
	Path Path `json:"path"`
	// the digest of the rows the file was made from.
	// Decides: whether the file is stale.
	// Since contract 2.0.
	SourceHash Digest `json:"source_hash"`
	// the digest of the bytes written.
	// Decides: whether the file was edited.
	// Since contract 2.0.
	WrittenHash Digest `json:"written_hash"`
	// Display only.
	// Since contract 2.0.
	Language Language `json:"language"`
	// the standing each rule had when the file was written.
	// Display only.
	// Since contract 2.0.
	Rules []RenderingManifestDocumentRenderingsRules `json:"rules"`
	// the anchors of the page's headings, each the text after # as the docs host makes it, in the page's order, an equal heading with the number it gets; left out or empty means they are not known.
	// Decides: whether a link into the page's last export has moved.
	// Since contract 2.0.
	// Absent means [].
	// Constraints: at most 10000 items.
	Anchors []string `json:"anchors,omitempty"`
	// the exported fields the profile left out of this file.
	// Display only.
	// Since contract 2.0.
	Omitted []Text `json:"omitted"`
	// who is to be credited for each kind of content in the file.
	// Display only.
	// Since contract 2.0.
	Attribution []RenderingManifestDocumentRenderingsAttribution `json:"attribution"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote RenderingManifestDocumentRenderings.
func (v RenderingManifestDocumentRenderings) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = v.Path.ToCanon()
	o["source_hash"] = v.SourceHash.ToCanon()
	o["written_hash"] = v.WrittenHash.ToCanon()
	o["language"] = v.Language.ToCanon()
	o["rules"] = listOf(v.Rules, RenderingManifestDocumentRenderingsRules.ToCanon)
	keep(o, "anchors", listOf(v.Anchors, textOf), len(v.Anchors) > 0)
	o["omitted"] = listOf(v.Omitted, Text.ToCanon)
	o["attribution"] = listOf(v.Attribution, RenderingManifestDocumentRenderingsAttribution.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member RenderingManifestDocumentRenderings has no
// field for, under its exact name, is refused.
func (v *RenderingManifestDocumentRenderings) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *RenderingManifestDocumentRenderings) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "path", "source_hash", "written_hash", "language", "rules", "anchors", "omitted", "attribution")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "path", &v.Path, readVia[Path]),
		field(o, at, "source_hash", &v.SourceHash, readVia[Digest]),
		field(o, at, "written_hash", &v.WrittenHash, readVia[Digest]),
		field(o, at, "language", &v.Language, readVia[Language]),
		field(o, at, "rules", &v.Rules, listRead(readVia[RenderingManifestDocumentRenderingsRules])),
		field(o, at, "anchors", &v.Anchors, listRead(readText)),
		field(o, at, "omitted", &v.Omitted, listRead(readVia[Text])),
		field(o, at, "attribution", &v.Attribution, listRead(readVia[RenderingManifestDocumentRenderingsAttribution])),
	)
}
