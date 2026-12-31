package coreapi

import (
	"github.com/birdtable/gragas/internal/core/proof"
)

// saying is r with say, the run's one func, in place of its own; a nil say
// leaves r as it is.
func (r BookReport) saying(say proof.Say) BookReport {
	if say != nil {
		r.say = say
	}
	return r
}
