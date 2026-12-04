package model

// What a release's bundle holds (docs/spec.md 16.9), as the engine assembles
// it before the contract writes it. Types only (A4): internal/core/release
// assembles a Bundle from the book and what the other contexts derived, and
// internal/core/contract writes it in the contract's shape. Every field says
// what it decides or that it is display only (arch.ports.19).

// Bundle is one bundle of a rulebook: the book as it stands, what the
// contexts derived from it, and the fields whose input is not built yet, each
// named as a gap. It holds no clock reading but the release's date and no
// signature: the content hash is computed over the digests.txt beside it.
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
	// Translations are the book's translations, each with whether the text it
	// translated has changed since. Display only.
	Translations []BundleTranslation `json:"translations"`
	// Guides are the path of each part's guide, by part slug, for the parts
	// that have one. Display only.
	Guides map[string]string `json:"guides,omitempty"`
	// Grid is the proof grid and its tested set. Display only.
	Grid ProofGrid `json:"grid"`
	// Proofs are the cell each binding's proof summary shows, by the binding,
	// for the bindings the grid has a cell of. Display only.
	Proofs map[BindingRef]Cell `json:"-"`
	// Coverage is the rules a tool holds and the entries a rule explains.
	// Display only.
	Coverage Coverage `json:"coverage"`
	// Conflicts are the findings of the open entry conflicts the release was
	// made over on a yes, worded as the gate words them. Display only.
	Conflicts []GateFinding `json:"conflicts,omitempty"`
	// Checkers are the checker code artifacts the rulebook declares. Display
	// only.
	Checkers []Checker `json:"checkers,omitempty"`
	// Adapters are the plugin each tool the bindings name is served by, in
	// the order the tools are first named. Display only.
	Adapters []BundleAdapter `json:"adapters,omitempty"`
	// Gaps are the fields whose input is not built yet, in the order of 16.9.
	// Decides: a bundle with a gap is refused by the writer, which names each.
	Gaps []BundleGap `json:"gaps,omitempty"`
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

// BundleTranslation is one translation with whether it is stale: the text it
// translated has changed since its hash was recorded.
type BundleTranslation struct {
	Translation
	// Stale says the authoritative text changed after it was translated.
	// Display only: a rendering marks it.
	Stale bool `json:"stale"`
}

// BundleAdapter is the plugin that serves one tool.
type BundleAdapter struct {
	// Tool is the tool's name. Display only.
	Tool string `json:"tool"`
	// Version is the serving plugin's version. Display only.
	Version string `json:"version"`
}

// BundleGap is one field of 16.9 the bundle cannot fill yet.
type BundleGap struct {
	// Field is the bundle's field, by its contract name, a dotted path for a
	// field inside another. Decides: the field the writer refuses over.
	Field string `json:"field"`
	// Why is what the field waits for. Display only.
	Why string `json:"why"`
}
