package model

// What a release's bundle holds (docs/spec.md 16.9), as the engine assembles
// it before the contract writes it. Types only (A4): internal/core/release
// assembles a Bundle from the book and what the other contexts derived, and
// internal/core/contract writes it in the contract's shape. Every field says
// what it decides or that it is display only (arch.ports.19).

// Bundle is one bundle of a rulebook: the book as it stands, what the
// contexts derived from it, and the fields whose input is not built, each
// named as a gap. It holds no clock reading but the release's date and no
// signature: the content hash is the fingerprint of the release's tree, which holds it.
type Bundle struct {
	// Contract is the contract version the bundle is written in. Decides: the
	// version a reader checks first.
	Contract string `json:"contract"`
	// Engine is the version of the engine that assembled it. Display only.
	Engine string `json:"engine"`
	// Release is the release the bundle is of. Decides: the version and date
	// the bundle is published under.
	Release BundleRelease `json:"release"`
	// Released is false for a working build marked unreleased. Decides:
	// whether a reader may take the bundle as a release.
	Released bool `json:"released"`
	// Book is the rulebook as the format read it. Decides: every entity the
	// bundle carries.
	Book Book `json:"book"`
	// Held is the derived standing and marks of each rule, in the order of
	// the book's rules. Display only: the bundle carries what the link context
	// derived and decides nothing on it.
	Held []Held `json:"held"`
	// Guides are the path of each part's guide, by part slug, for the parts
	// that have one. Display only.
	Guides map[string]string `json:"guides,omitempty"`
	// Grid is the proof grid and its tested set. Display only.
	Grid ProofGrid `json:"grid"`
	// Proofs are the cell each binding's proof summary shows, by the binding,
	// for the bindings the grid has a cell of. Display only.
	Proofs map[BindingRef]Cell `json:"-"`
	// Chain is the resolved chain of the book, as it was derived for the
	// bundle. Decides: what the release folder's presets hold.
	Chain Chain `json:"-"`
	// Coverage is the rules a tool holds and the entries a rule explains.
	// Display only.
	Coverage Coverage `json:"coverage"`
	// Conflicts are the findings of the open entry conflicts the release was
	// made over on a yes, worded as the gate words them. Display only.
	Conflicts []GateFinding `json:"conflicts,omitempty"`
	// Code is each checker code artifact as the release lists it, by name.
	// Decides: the bundle's checker code lists each at its digest.
	Code []CheckerRecord `json:"code,omitempty"`
	// Refusals are what the release is refused over, each with why: checker
	// code without tests, without the review the governance requires, or by
	// a publisher it does not name. Decides: the writer refuses a bundle
	// with one, naming each.
	Refusals []BundleRefusal `json:"refusals,omitempty"`
	// Adapters are the plugin each tool the bindings name is served by, in
	// the order the tools are first named. Display only.
	Adapters []BundleAdapter `json:"adapters,omitempty"`
	// Presets are the preset file of each tool a plugin writes one for, in
	// the order of the tool and path. Decides: the bundle lists each preset
	// and each as an asset of the release at its digest, which a project's
	// copy is accepted by.
	Presets []BundlePreset `json:"presets,omitempty"`
	// TrialShipped are the releases that shipped each rule on trial, by the
	// rule's id, each a version in release order. Display only: the gate
	// counts its trial window from the history itself.
	TrialShipped map[RuleID][]string `json:"trial_shipped,omitempty"`
	// Health are the seven numbers of the release, in S29's order, each with
	// its value or the reason it has none. Decides: the writer refuses a
	// bundle holding a number with no value, naming it and why, since the
	// contract has no place for one.
	Health []BundleNumber `json:"health,omitempty"`
	// HealthResolved are the same seven over the resolved chain an overlay's
	// release presents (S54), none for a rulebook that is no overlay. Decides:
	// the folder holds a second set of numbers where there is one, and a
	// number that is not one of the seven is refused as Health's is.
	HealthResolved []BundleNumber `json:"health_resolved,omitempty"`
	// Resolved is each entry of the resolved chain with the layer it is from
	// and what that layer did to it, for an overlay released over its parent.
	// Display only: Chain and Refusals say what the release is refused over.
	Resolved Resolved `json:"-"`
	// Derived says the bump, the changelog and the rule maps were derived for
	// this bundle. Decides: the writer refuses a bundle that is not, since
	// the contract needs all three.
	Derived bool `json:"derived,omitempty"`
	// Bump is the release's bump from the last release's version, major for
	// a first release. Decides: the writer refuses a bundle with none.
	Bump string `json:"bump,omitempty"`
	// Changelog is this release's changelog. Display only.
	Changelog ChangelogRelease `json:"changelog"`
	// RuleMaps are the maps toward each rulebook the book declares one for.
	// Display only.
	RuleMaps []BundleRuleMap `json:"rule_maps,omitempty"`
	// Gaps are the fields whose input is not built yet, in the order of 16.9.
	// Decides: a bundle with a gap is refused by the writer, which names each.
	Gaps []BundleGap `json:"gaps,omitempty"`
}

// BundleNumber is one of the release's seven health numbers.
type BundleNumber struct {
	// Name is the number's name. Display only.
	Name string `json:"name"`
	// Value is the number, nil where it cannot be established. Display only.
	Value *float64 `json:"value,omitempty"`
	// Reason is why Value is nil, "" where it is not. Display only.
	Reason string `json:"reason,omitempty"`
}

// BundleRuleMap is the map of the rulebook released toward one other.
type BundleRuleMap struct {
	// Toward is the name of the rulebook mapped toward. Decides: which
	// rulebook the map leads to, so which map a switch to that rulebook reads.
	Toward string `json:"toward"`
	// Rows are the rows, in the order of their left ids. Decides: the rows a
	// switch reads each rule left by, and re-keys its waivers and baselines by.
	Rows []RuleMapRow `json:"rows"`
}

// BundleRelease is what a bundle says of its release.
type BundleRelease struct {
	// Version is the release's version. Decides: the version the bundle is
	// published under.
	Version string `json:"version"`
	// Date is the release's date, the one clock reading the bundle holds.
	// Display only.
	Date string `json:"date"`
	// Note is the release note, "" for none. Display only.
	Note string `json:"note,omitempty"`
}

// BundleAdapter is the plugin that serves one tool.
type BundleAdapter struct {
	// Tool is the tool's name. Display only.
	Tool string `json:"tool"`
	// Version is the serving plugin's version. Display only.
	Version string `json:"version"`
}

// BundlePreset is one generated preset file of a release: the one file the
// plugin of its tool writes, as presets/<tool>/<path> below the rulebook.
type BundlePreset struct {
	// Tool is the tool the preset configures, which also names it: a
	// plugin writes one preset file of its tool, and a project's lock names
	// the preset it imports by it. Decides: the bundle lists the preset under
	// this name.
	Tool string `json:"tool"`
	// Path is the file's path below the rulebook's folder, presets/<tool>/<path>.
	// Decides: the release's asset is listed at it.
	Path string `json:"path"`
	// Digest is the digest of the file's bytes in the prefixed form.
	// Decides: a project accepts a fetched or copied preset by it.
	Digest string `json:"digest"`
	// Entries are how many entries of the tool the preset ships. Display
	// only.
	Entries int `json:"entries"`
}

// CheckerRecord is one artifact of checker code as a release lists it (16.9,
// S23): the rulebook's own, digested from its folder, or a parent's or an
// import's by reference at the digest its own release lists, never copied.
type CheckerRecord struct {
	// Name is the artifact's name. Decides: the bundle's checker code lists
	// it by name.
	Name string `json:"name"`
	// Publisher is who publishes it. Decides: the bundle's checker code
	// lists it under this publisher, and the release refuses one the
	// governance does not name.
	Publisher string `json:"publisher"`
	// Tool is the tool it is for. Display only.
	Tool string `json:"tool"`
	// Licence is its licence, "" for none given. Display only.
	Licence string `json:"licence,omitempty"`
	// Digest is the digest of its files in the prefixed form: the rulebook's
	// own computed from its folder, a reference's as its rulebook lists it.
	// Decides: a consumer accepts fetched code by it.
	Digest string `json:"digest"`
	// TestsPresent says its declaration names its tests. Decides: the
	// release refuses the rulebook's own artifact without.
	TestsPresent bool `json:"tests_present"`
	// ReviewedBy are the people a checker-review entry records as having
	// reviewed it at Digest, in the order of the history. Decides: the
	// release refuses the rulebook's own artifact where the governance
	// requires a second reviewer and none of them is an owner other than the
	// publisher.
	ReviewedBy []string `json:"reviewed_by,omitempty"`
	// From is the rulebook it is listed under by reference, "" for the
	// rulebook's own. Decides: the bundle's checker code lists it by
	// reference, and nothing of it is copied into the release, so the digest
	// list has no line of it.
	From string `json:"from,omitempty"`
}

// BundleRefusal is one thing a release is refused over.
type BundleRefusal struct {
	// Subject is what is refused, such as checker code wrapcheck-plugin.
	// Display only.
	Subject string `json:"subject"`
	// Why is the named reason. Display only.
	Why string `json:"why"`
}

// BundleGap is one field of 16.9 the bundle cannot fill.
type BundleGap struct {
	// Field is the bundle's field, by its contract name, a dotted path for a
	// field inside another. Decides: the field the writer refuses over.
	Field string `json:"field"`
	// Why is what the field waits for. Display only.
	Why string `json:"why"`
}
