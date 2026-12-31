package model

// FixtureRequest is the request of contract fixture: the folder the files go
// into, and where the command runs.
type FixtureRequest struct {
	// Out is the folder to write into, as it was typed, and Apply writes.
	Out   string
	Apply bool
	// Here is the working folder. A run that writes needs it.
	Here Root
	// Engine is the engine's version and Run the run's id, for the journal.
	Engine, Run string
}
