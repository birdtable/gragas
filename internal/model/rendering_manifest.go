package model

// RenderingState is what a re-read says of one file a manifest lists.
type RenderingState string

// The states of a listed file. A file that was both edited and overtaken by
// its source reads as edited.
const (
	RenderingCurrent RenderingState = "current"
	RenderingStale   RenderingState = "stale"
	RenderingEdited  RenderingState = "edited"
	RenderingMissing RenderingState = "missing"
)

// RenderingManifest lists the files a docs export wrote into one folder. It
// is its own JSON document, beside those files, and carries no clock reading.
type RenderingManifest struct {
	// Profile is the docs profile the files were written for.
	Profile string
	// Accepted are the sets of omitted fields a yes accepted.
	Accepted   []Acceptance
	Renderings []Rendering
}

// Acceptance is one yes to a set of omitted fields: the fields, the digest of
// that set, who said it and when the plan was made. The yes itself is a line of
// the history, which alone holds the plan's digest.
type Acceptance struct {
	Fields    []string
	Set       string
	Who, When string
}

// Rendering is one written file.
type Rendering struct {
	// Path is relative to the manifest's folder, with slashes.
	Path string
	// SourceHash is the digest of the rows the file was made from, and
	// WrittenHash that of the bytes written.
	SourceHash  string
	WrittenHash string
	Language    string
	Rules       []RenderingRule
	// Anchors are those of the file's headings, in its order; nil means
	// they are not known.
	Anchors []string
	// Omitted are the exported fields the profile left out of this file.
	Omitted     []string
	Attribution []Attribution
}

// RenderingRule is the standing a rule had when its file was written.
type RenderingRule struct {
	Rule     string
	Standing string
}

// Attribution credits one kind of content of a file: rules, presets or
// checker_code.
type Attribution struct {
	Kind    string
	Licence string
	Text    string
}

// RenderingFile is one listed file as a re-read found it.
type RenderingFile struct {
	Path  string
	State RenderingState
}
