package model

// PresetStop is a project no file is placed in: not ready where there is none
// to place or to compare, refused where the release is not fit to place one.
// Why says so and Next is the way on. Nothing is written.
type PresetStop struct {
	Word      Word
	Why, Next string
}

func (e *PresetStop) Error() string { return e.Why }
