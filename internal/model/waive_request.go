package model

// WaiveRule is the request of gragas waive: one rule waived for one path of
// the project, with why, who answers for it and until when (spec 16.6). The
// waiver is the project's record of an exception; gragas never writes the
// tool's suppression itself.
type WaiveRule struct {
	// Rule is the rule id or alias waived, as typed: an id or alias of the
	// release the project's lock names.
	Rule string
	// Path is the file, folder or pattern the waiver covers, relative to the
	// project's root, slash-separated.
	Path string
	// Reason is one sentence, on one line.
	Reason string
	// Kind is why the waiver stands.
	Kind WaiverKind
	// Owner is the person or team who answers for it.
	Owner string
	// Expiry is the day it expires, YYYY-MM-DD, today or later.
	Expiry string
	// Ticket is a tracker reference; "" for none.
	Ticket string
}
