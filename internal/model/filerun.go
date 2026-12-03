package model

// The outcomes of a run of the file journal; an open run has none.
const (
	RunDone       = "done"
	RunRolledBack = "rolled back"
)

// FileRun is one run of writes as the file journal holds it.
type FileRun struct {
	// ID is the run's name: 1 to 64 letters, digits, dashes or underscores.
	ID string
	// Outcome is RunDone, RunRolledBack, or "" while the run is open.
	Outcome string
	// Began is when the run began, in seconds, UTC.
	Began int64
	// Extra is the caller's own JSON value, compacted, or nil. The journal
	// hands it back and never reads it.
	Extra []byte
	// Kept is the files of the run, in the order it first touched each.
	Kept []FileKept
}

// FileKept is one file of a run: where its old bytes are kept, and its
// SHA-256 either side of the run, in lower-case hex.
type FileKept struct {
	// Path is the file, slash-separated and relative to the run's root.
	Path string
	// At is where the copy of the old bytes lies, an absolute path outside
	// the root that a person can copy them from by hand; the copy of a file
	// that was not there is empty. It is shown to a person, and decides
	// nothing (arch.ports.19).
	At string
	// Existed is whether the file was there before the run.
	Existed bool
	// Before is the file before the run, "" where it did not exist.
	Before string
	// After is what the run's last operation on the file left, a roll-back's
	// aside, "" where that left none.
	After string
}
