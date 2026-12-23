package model

// PresetStop is a project no file is placed in: not ready where there is none
// to place or to compare, refused where the release is not fit to place one.
// Why says so and Next is the way on. Nothing is written.
type PresetStop struct {
	Word      Word
	Why, Next string
	// Advice is whether Next is words to act on. Left out, Next is a line to
	// type, which is given whole or not at all.
	Advice bool
	// Cause is why the release is not fit to place a file, nil for any other
	// stop.
	Cause error
}

func (e *PresetStop) Error() string { return e.Why }

// Unwrap is the cause.
func (e *PresetStop) Unwrap() error { return e.Cause }
