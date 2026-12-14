package model

// RunExtra is the extra of a run of the file journal: what the run is, given
// to Begin before its first effect, as one JSON object. The journal keeps it
// and never reads it; the journal listing, restore, the cache's age and
// recovery read it back from FileRun.Extra. The run's close is the journal's
// own outcome (FileRun.Outcome): done, rolled back, or none while it is open.
type RunExtra struct {
	// Command is the command as a person typed it.
	Command string
	// Plan is the digest of the plan the run carries out, empty for a run
	// that has none.
	Plan string
	// Engine is the version of the engine that began the run.
	Engine string
	// Word is how a run that writes no file ended, known before Begin:
	// refused, moved or crash. Empty for a run whose outcome alone says how
	// it ended.
	Word string
	// File is the file a refused run refused on, when it names one.
	File string
	// Agreed and Planned are the plan digest a person said yes to and the
	// one made under the lock, for a run that ended moved.
	Agreed  string
	Planned string
	// Recovered are the runs this run rolled back with Recover before its
	// own plan, oldest first: the record of who rolled each back.
	Recovered []string
	// Detail is the command's own JSON value as its bytes, or nothing: a
	// refused proof's tool and why.
	Detail []byte
}

// State is how run ended as a person reads it: the word its extra names
// when it ended before a write, else its outcome, else "open".
func (e RunExtra) State(run FileRun) string {
	switch {
	case e.Word != "" && run.Outcome == RunDone:
		return e.Word
	case run.Outcome != "":
		return run.Outcome
	}
	return "open"
}
