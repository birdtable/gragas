package model

// ProjectLayout is the file sets a project declares of its own:
// .gragas/layout.json. They are held beside the book's and take none away.
type ProjectLayout struct {
	Sets   []FolderSet `json:"sets"`
	Format int         `json:"format"`
}

// FileSetRow is one set the project check judged, and how many folders its
// glob matched: none is a set that held nothing.
type FileSetRow struct {
	Rule    string `json:"rule"`
	In      string `json:"in"`
	Folders int    `json:"folders"`
}

// FolderSet says what each folder that In matches holds: every name of Holds,
// and with Only no other. A name is one part of a path, a file or a folder.
// Rule is the rule a finding of the set is of; a set of a book's binding takes
// its rule from the binding and writes none.
type FolderSet struct {
	Rule  string   `json:"rule,omitzero"`
	In    string   `json:"in"`
	Holds []string `json:"holds"`
	Only  bool     `json:"only,omitzero"`
}
