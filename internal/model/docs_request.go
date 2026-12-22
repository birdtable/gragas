package model

// DocsRequest is the request of docs: the profile the pages are written for,
// the folder they go into, and where the command runs.
type DocsRequest struct {
	// Profile is the docs host's profile.
	Profile string
	// Out is the folder to write into, and Below is Out again when it lies
	// below the working folder, in slashes, and "" when it does not.
	Out, Below string
	// Here is the working folder, and Pinned says it is a project's: the
	// rules are then those of the release PinFile pins.
	Here    Root
	Pinned  bool
	PinFile string
	// NamesFile is the private names list, "" for none.
	NamesFile string
	// Engine is the engine's version and Run the run's id, for the journal.
	Engine, Run string
}
