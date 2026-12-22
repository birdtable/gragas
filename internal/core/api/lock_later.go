package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
)

// laterHint is the way out of a lock this gragas may not write over.
const laterHint = "install a newer gragas"

// laterLock is why this gragas writes nothing over the lock read from file,
// or "" when it may: a lock of form 2 lists files written, which this gragas
// reads and does not write.
func laterLock(file string, lock *model.LockRecord) string {
	if lock == nil || lock.Format < 2 {
		return ""
	}
	return fmt.Sprintf("%s is of format %d, which this gragas reads and does not write: a newer gragas writes it, and nothing is changed", file, lock.Format)
}
