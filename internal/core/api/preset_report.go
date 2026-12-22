package coreapi

// A PresetState is the answer of gragas preset under --json and the lines of
// its screen: each file with whether it was, or would be, written, is the same
// as the book makes, or differs.
type PresetState string

const (
	// PresetWritten is a file the run wrote: the root sets it only after the
	// change ended done. A dry run reports the file as differing.
	PresetWritten PresetState = "written"
	// PresetSame is a file already what the book makes.
	PresetSame PresetState = "same"
	// PresetDiffers is a file that is not what the book makes, or is not there.
	PresetDiffers PresetState = "differs"
	// PresetDropped is a placed file the lock holds and its release places no
	// more. First says what --apply does to it.
	PresetDropped PresetState = "dropped"
)

// A PresetFileState is one file of the answer. First says, of a file that
// differs, where: that it is not there, or the first line that is not what the
// book makes.
type PresetFileState struct {
	Path  string      `json:"path"`
	Tool  string      `json:"tool"`
	State PresetState `json:"state"`
	First string      `json:"first,omitempty"`
}

// A PresetReport is what gragas preset answers with under --json: every file
// compared, how many that is, the files the project owns, and the tools the
// identity lists as hand-written. Neither of the last two is compared.
type PresetReport struct {
	Files       []PresetFileState `json:"files"`
	Compared    int               `json:"compared"`
	Owned       []string          `json:"owned,omitempty"`
	HandWritten []string          `json:"hand_written,omitempty"`
	// Notes say what of the upstream lists is not written, and why.
	Notes []string `json:"notes,omitempty"`
	// lists and listNotes are what ReadUpstreamLists read, for the change that
	// writes them.
	lists     []PresetFile
	listNotes []string
}
