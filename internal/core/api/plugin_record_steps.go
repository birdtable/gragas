package coreapi

// The run of the file journal the steps of a recording are made under.

import (
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// beginSteps begins the run of the file journal the steps of the recording
// are made under, before the first of them starts: the run named for the
// recording's own with -steps, or, where the journal holds that name
// already, the first of -steps-2, -steps-3 and on that it does not. A run
// id is never used twice, so only a plan that is not applied, whose run is
// a label every dry run shares, takes a number.
func beginSteps(p port.Ports, ask PluginRecordAsk) (port.FileChange, error) {
	extra, err := apply.ExtraBytes(model.RunExtra{Command: ask.Ask.Command, Engine: ask.Ask.Engine})
	if err != nil {
		return nil, fmt.Errorf("the steps of the recording could not be journalled: %w", err)
	}
	run, err := stepsRun(p, ask)
	if err != nil {
		return nil, fmt.Errorf("the steps of the recording could not be journalled: %w", err)
	}
	ch, err := p.FileJournal.Begin(ask.Ask.Root, run, extra)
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

// stepsRun is the name of the run the steps are made under, beginSteps says
// which.
func stepsRun(p port.Ports, ask PluginRecordAsk) (string, error) {
	runs, err := p.FileJournal.Runs(ask.Ask.Root)
	if err != nil {
		return "", err
	}
	taken := make(map[string]bool, len(runs))
	for _, r := range runs {
		taken[r.ID] = true
	}
	run := ask.Ask.Run + "-steps"
	for n := 2; taken[run]; n++ {
		run = fmt.Sprintf("%s-steps-%d", ask.Ask.Run, n)
	}
	return run, nil
}
