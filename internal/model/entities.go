package model

// Term is a word a rulebook defines once.
type Term struct {
	// Slug is the term's key. Decides.
	Slug string `json:"slug"`
	// Definition says what the word means. Display only.
	Definition string `json:"definition"`
	// Literal is the header name, package or other literal the term stands
	// for, so statements stay neutral. Decides: the prose lint matches it.
	Literal string `json:"literal,omitempty"`
	// Status is active or retired; empty is active. A retired term stays in
	// the file and no statement may use it. Decides: history guards it.
	Status Status `json:"status,omitempty"`
}

// SourceKind is what a source is.
type SourceKind string

// The seven kinds of source.
const (
	SourceStandard       SourceKind = "standard"
	SourceGuide          SourceKind = "guide"
	SourceStudy          SourceKind = "study"
	SourceIncident       SourceKind = "incident"
	SourceDecisionRecord SourceKind = "decision-record"
	SourceVendorDocument SourceKind = "vendor-document"
	SourceOwnDecision    SourceKind = "own-decision"
)

// SourceKinds is the closed set.
func SourceKinds() []SourceKind {
	return []SourceKind{SourceStandard, SourceGuide, SourceStudy, SourceIncident, SourceDecisionRecord,
		SourceVendorDocument, SourceOwnDecision}
}

// Source is a thing the rules cite.
type Source struct {
	// Slug is the source's key. Decides: a citation names it.
	Slug string `json:"slug"`
	// Kind is what the source is. Decides: an own decision counts as a
	// source.
	Kind SourceKind `json:"kind"`
	// Title names the source. Display only.
	Title string `json:"title"`
	// Locator says where the source is: a URL, an ISBN, a DOI, an RFC or a
	// decision slug. Display only.
	Locator string `json:"locator"`
	// Attribution credits the source's author. Display only.
	Attribution string `json:"attribution,omitempty"`
	// Verified is the day someone opened the source, as YYYY-MM-DD. Kept so a
	// reviewer sees how long ago a source was last read; nothing computes from
	// it. Display only.
	Verified string `json:"verified,omitempty"`
}

// Decision is something decided, with its reasons.
type Decision struct {
	// Slug is the decision's key. Decides: history, exclusions and rules name
	// it.
	Slug string `json:"slug"`
	// Title names the decision. Display only.
	Title string `json:"title"`
	// Text is what was decided and why. Display only.
	Text string `json:"text"`
	// Rejected are the options that were not taken. Display only.
	Rejected []string `json:"rejected,omitempty"`
	// Cites are the sources, rules and bindings the decision rests on.
	Cites *Cites `json:"cites,omitempty"`
	// Who made the decision. Display only.
	Who string `json:"who"`
	// Date is the day it was made, as YYYY-MM-DD. Display only.
	Date string `json:"date"`
	// Supersedes is the decision this one replaces. Decides.
	Supersedes string `json:"supersedes,omitempty"`
	// SupersededBy is the decision that replaced this one. Decides.
	SupersededBy string `json:"superseded_by,omitempty"`
}

// Cites are what a decision rests on.
type Cites struct {
	// Sources are source slugs.
	Sources []string `json:"sources,omitempty"`
	// Rules are rule ids.
	Rules []RuleID `json:"rules,omitempty"`
	// Bindings are bindings, each written <rule id> <tool> <key>.
	Bindings []string `json:"bindings,omitempty"`
}

// Exclusion is an overlay dropping a parent's rule, with a decision.
type Exclusion struct {
	// Overlay is the overlay's name. Decides: part of the exclusion's key.
	Overlay string `json:"overlay"`
	// Rule is the parent's rule id. Decides: part of the exclusion's key.
	Rule RuleID `json:"rule"`
	// Number is the sequence number, the last part of the key. Decides.
	Number int `json:"number"`
	// Decision is the slug of the decision that excluded the rule. Decides.
	Decision string `json:"decision"`
	// Who made the exclusion. Display only.
	Who string `json:"who"`
	// When it was made, as UTC text to the second. Display only.
	When string `json:"when"`
	// Lifted is set when the exclusion was lifted. A lifted record stays.
	Lifted *Lifted `json:"lifted,omitempty"`
}

// Lifted is how an exclusion was lifted.
type Lifted struct {
	// Decision is the slug of the decision that lifted it. Decides.
	Decision string `json:"decision"`
	// Who lifted it. Display only.
	Who string `json:"who"`
	// When it was lifted, as UTC text to the second. Display only.
	When string `json:"when"`
}
