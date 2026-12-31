package coreapi

import (
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// waitsOf are the rules l's lock says wait.
func waitsOf(l project.Loaded) []model.LockWait {
	return l.Records.Lock.WaitRows()
}
