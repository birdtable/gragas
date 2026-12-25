package plugins

import (
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// InputClash is the first input of m that is one name, on a disk that folds
// case, with a file build may answer or an input before it, or a folder of or
// under one, and that other name; ok is false where each is a file of its own.
func InputClash(m plugin.Tool) (input, other string, ok bool) {
	if m.Build == nil {
		return "", "", false
	}
	held := slices.Clone(m.Build.Names)
	for _, in := range m.Build.Inputs {
		for _, before := range held {
			if sameOrUnder(in, before) {
				return in, before, true
			}
		}
		held = append(held, in)
	}
	return "", "", false
}
