package coreapi

// The run of the file journal the steps of a recording are made under.

import (
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// beginSteps begins the run of the file journal the steps of the recording
// are made under, before the first of them starts.
func beginSteps(p port.Ports, ask PluginRecordAsk) (port.FileChange, error) {
	extra, err := apply.ExtraBytes(model.RunExtra{Command: ask.Ask.Command, Engine: ask.Ask.Engine})
	if err != nil {
		return nil, fmt.Errorf("the steps of the recording could not be journalled: %w", err)
	}
	ch, err := p.FileJournal.Begin(ask.Ask.Root, ask.Ask.Run+"-steps", extra)
	if err != nil {
		return nil, fmt.Errorf("the steps of the recording could not be journalled: %w", err)
	}
	return ch, nil
}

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
