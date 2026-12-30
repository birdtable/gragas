// Written by gragas-generate from internal/host/assets/contract/schema/v3/document-tags.schema.json; edits are lost, so edit the source and run task gen.

package contract

import "github.com/birdtable/gragas/internal/canon"

// TagsDocument is the tags the files of a project show and its pin does not hold, as bare gragas tags writes them.
type TagsDocument struct {
	// Decides: which contract version's schema reads the document, and whether it is read or ends not ready on a newer major.
	// Since contract 3.2.
	Contract Contract `json:"contract"`
	// the folders of projects with a pin of their own, which are not looked into.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	LeftOut []Text `json:"left_out"`
	// how many signs the pinned rulebook has; at 0 no tag can be suggested, whatever the files show.
	// Decides: whether an empty list means the files show no further tag or that none can be looked for.
	// Since contract 3.2.
	// Constraints: at least 0.
	Signs int `json:"signs"`
	// the folders whose files show a tag the pin does not hold.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Units []TagsDocumentUnits `json:"units"`
	// what was not read, and why.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Unread []TagsDocumentUnread `json:"unread"`
	// empty whenever something is unread, since what was not read may show the tag.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Unseen []TagsDocumentUnseen `json:"unseen"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote TagsDocument.
func (v TagsDocument) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = v.Contract.ToCanon()
	o["left_out"] = listOf(v.LeftOut, Text.ToCanon)
	o["signs"] = wholeOf(v.Signs)
	o["units"] = listOf(v.Units, TagsDocumentUnits.ToCanon)
	o["unread"] = listOf(v.Unread, TagsDocumentUnread.ToCanon)
	o["unseen"] = listOf(v.Unseen, TagsDocumentUnseen.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member TagsDocument has no
// field for, under its exact name, is refused.
func (v *TagsDocument) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *TagsDocument) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "contract", "left_out", "signs", "units", "unread", "unseen")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "contract", &v.Contract, readVia[Contract]),
		field(o, at, "left_out", &v.LeftOut, listRead(readVia[Text])),
		field(o, at, "signs", &v.Signs, readWhole),
		field(o, at, "units", &v.Units, listRead(readVia[TagsDocumentUnits])),
		field(o, at, "unread", &v.Unread, listRead(readVia[TagsDocumentUnread])),
		field(o, at, "unseen", &v.Unseen, listRead(readVia[TagsDocumentUnseen])),
	)
}

// TagsDocumentUnitsSuggested is has the shape the schema gives it.
type TagsDocumentUnitsSuggested struct {
	// the command that shows the addition and writes it, empty where the line cannot be repeated.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Add TextOrEmpty `json:"add"`
	// absent where the file itself shows the tag, else the dependency its manifest names.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	// Absent means null.
	Dependency *Text `json:"dependency,omitempty"`
	// the first file it is seen by.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	File Text `json:"file"`
	// how many further files show it, absent where there is none.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	// Absent means null.
	// Constraints: at least 1.
	More *int `json:"more,omitempty"`
	// how many rules would begin to apply with the tag in the pin.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	// Constraints: at least 0.
	Rules int `json:"rules"`
	// the tag, written dimension:name.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Tag Text `json:"tag"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote TagsDocumentUnitsSuggested.
func (v TagsDocumentUnitsSuggested) ToCanon() canon.Value {
	o := canon.Object{}
	o["add"] = v.Add.ToCanon()
	keepPtr(o, "dependency", v.Dependency, Text.ToCanon)
	o["file"] = v.File.ToCanon()
	keepPtr(o, "more", v.More, wholeOf)
	o["rules"] = wholeOf(v.Rules)
	o["tag"] = v.Tag.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member TagsDocumentUnitsSuggested has no
// field for, under its exact name, is refused.
func (v *TagsDocumentUnitsSuggested) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *TagsDocumentUnitsSuggested) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "add", "dependency", "file", "more", "rules", "tag")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "add", &v.Add, readVia[TextOrEmpty]),
		field(o, at, "dependency", &v.Dependency, ptrRead(readVia[Text])),
		field(o, at, "file", &v.File, readVia[Text]),
		field(o, at, "more", &v.More, ptrRead(readWhole)),
		field(o, at, "rules", &v.Rules, readWhole),
		field(o, at, "tag", &v.Tag, readVia[Text]),
	)
}

// TagsDocumentUnits is has the shape the schema gives it.
type TagsDocumentUnits struct {
	// the folder, . the project's root.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Dir Text `json:"dir"`
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Suggested []TagsDocumentUnitsSuggested `json:"suggested"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote TagsDocumentUnits.
func (v TagsDocumentUnits) ToCanon() canon.Value {
	o := canon.Object{}
	o["dir"] = v.Dir.ToCanon()
	o["suggested"] = listOf(v.Suggested, TagsDocumentUnitsSuggested.ToCanon)
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member TagsDocumentUnits has no
// field for, under its exact name, is refused.
func (v *TagsDocumentUnits) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *TagsDocumentUnits) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "dir", "suggested")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "dir", &v.Dir, readVia[Text]),
		field(o, at, "suggested", &v.Suggested, listRead(readVia[TagsDocumentUnitsSuggested])),
	)
}

// TagsDocumentUnread is has the shape the schema gives it.
type TagsDocumentUnread struct {
	// the file, . the project.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Path Text `json:"path"`
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Why Text `json:"why"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote TagsDocumentUnread.
func (v TagsDocumentUnread) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = v.Path.ToCanon()
	o["why"] = v.Why.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member TagsDocumentUnread has no
// field for, under its exact name, is refused.
func (v *TagsDocumentUnread) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *TagsDocumentUnread) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "path", "why")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "path", &v.Path, readVia[Text]),
		field(o, at, "why", &v.Why, readVia[Text]),
	)
}

// TagsDocumentUnseen is has the shape the schema gives it.
type TagsDocumentUnseen struct {
	// the command that removes it, empty where the line cannot be repeated.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Remove TextOrEmpty `json:"remove"`
	// a tag of the pin with no sign left.
	// Decides: which tags a person or an agent adds or removes.
	// Since contract 3.2.
	Tag Text `json:"tag"`
}

// ToCanon is v as canon's value tree, as encoding/json wrote TagsDocumentUnseen.
func (v TagsDocumentUnseen) ToCanon() canon.Value {
	o := canon.Object{}
	o["remove"] = v.Remove.ToCanon()
	o["tag"] = v.Tag.ToCanon()
	return o
}

// FromCanon reads c, a value canon decoded, into v: a member TagsDocumentUnseen has no
// field for, under its exact name, is refused.
func (v *TagsDocumentUnseen) FromCanon(c canon.Value) error { return v.fromAt(c, "") }

// fromAt is FromCanon of the value at the JSON Pointer at.
func (v *TagsDocumentUnseen) fromAt(c canon.Value, at string) error {
	o, err := objectAt(c, at, "remove", "tag")
	if o == nil {
		return err
	}
	return first(
		field(o, at, "remove", &v.Remove, readVia[TextOrEmpty]),
		field(o, at, "tag", &v.Tag, readVia[Text]),
	)
}
