package model

// ExplorerRequest is the request of explorer: the packaging, the folder the
// explorer goes into, and where the command runs.
type ExplorerRequest struct {
	// Packaging is the form of the explorer to write.
	Packaging string
	// Out is the folder to write into, and Below is Out again when it lies
	// below the working folder, in slashes, and "" when it does not.
	Out, Below string
	// Here is the working folder, and Pinned says it is a project's: the
	// rules are then those of the release PinFile pins.
	Here    Root
	Pinned  bool
	PinFile string
	// Report is the project's report file below its root, which the standalone
	// page carries for its here view, "" for none.
	Report string
	// NamesFile is the private names list, "" for none.
	NamesFile string
	// Engine is the program's version, which the page holds its rows to, and
	// Run the run's id, for the journal.
	Engine, Run string
}

// ExplorerExport is how a write of the explorer ended.
type ExplorerExport struct {
	Schema int  `json:"schema"`
	Word   Word `json:"word"`
	// Released is false for the explorer of a rulebook's working files.
	Released bool `json:"released"`
	// Version is the pinned release the page shows, absent for working files.
	Version string `json:"version,omitempty"`
	// Report says the page carries the project's report, for its here view.
	Report  bool     `json:"report"`
	Written []string `json:"written"`
	Removed []string `json:"removed"`
	// Edited are the files replaced although somebody had edited them, and
	// Left those no export writes any more that stay because somebody had.
	Edited []string `json:"edited"`
	Left   []string `json:"left"`
	// Why and Hint say why a run that did not write ended as it did.
	Why  string `json:"why,omitempty"`
	Hint string `json:"hint,omitempty"`
}

// ExplorerExportSchema is the schema number of ExplorerExport.
const ExplorerExportSchema = 1
