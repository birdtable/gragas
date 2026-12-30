package coreapi

// The end of the run of the file journal the steps of a recording are made
// under, which begins as a read's (beginReadRun).

import (
	"fmt"

	"github.com/birdtable/gragas/internal/port"
)

// closeSteps ends the run the steps were made under: done when the path set
// that outcome, rolled back otherwise. The recording writes no file under it,
// so the roll-back puts nothing back. The journal takes no context, so it is
// made even when the caller's is done.
func closeSteps(ch port.FileChange, outcome string) error {
	if outcome != "done" {
		if err := ch.RollBack(); err != nil {
			return fmt.Errorf("the steps of the recording could not be rolled back in the journal: %w", err)
		}
		return nil
	}
	if err := ch.Done(); err != nil {
		return fmt.Errorf("the steps of the recording could not be closed in the journal: %w", err)
	}
	return nil
}
