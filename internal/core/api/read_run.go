package coreapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// readNames is how many names a read tries for its run.
const readNames = 9

// readRun is the run of the file journal of one plugin read of configs. A
// read starts programs, so it has a run of its own with its own id, apart
// from the plan's: it is begun before the first start and ended after the
// last, so a read that never ends is an open run, and an apply's own run
// keeps its own id. A read writes no file, so rolling it back puts nothing
// back. The import, the audit's plugin read and the steps of a recording are its
// callers.
type readRun struct {
	ch port.FileChange
}

// beginReadRun begins the run of a read of the configs of tool and returns
// it. A journal that refuses the run ends the read. A run is named by the
// clock and the tool, so two reads begun in one step of the clock are named
// alike: where the journal holds the name, the next takes -2, up to -9. The
// tries share the command's one wait.
func beginReadRun(_ context.Context, fj port.FileJournal, clock port.Clock, ask model.ChangeAsk, tool string) (*readRun, error) {
	id := fmt.Sprintf("read-%d-%s", clock.Now().UnixNano(), digest.Hex([]byte(tool))[:8])
	detail, err := json.Marshal(map[string]string{"read": tool})
	if err != nil {
		return nil, fmt.Errorf("the read of %s could not be journalled: %w", tool, err)
	}
	extra, err := apply.ExtraBytes(model.RunExtra{Command: ask.Command, Engine: ask.Engine, Detail: detail})
	if err != nil {
		return nil, fmt.Errorf("the read of %s could not be journalled: %w", tool, err)
	}
	ch, err := fj.Begin(ask.Root, id, extra)
	for n := 2; n <= readNames && errors.Is(err, fs.ErrExist); n++ {
		ch, err = fj.Begin(ask.Root, fmt.Sprintf("%s-%d", id, n), extra)
	}
	switch {
	case errors.Is(err, port.ErrRunOpen):
		return nil, fmt.Errorf("the read of %s could not be journalled: %w; run `%s`", tool, err, RecoverLine)
	case errors.Is(err, port.ErrHeld):
		return nil, fmt.Errorf("the read of %s could not be journalled: %w; run the command again when the other run has ended", tool, err)
	case err != nil:
		return nil, fmt.Errorf("the read of %s could not be journalled: %w", tool, err)
	}
	return &readRun{ch: ch}, nil
}

// end ends the run: done when the read ended with no error, rolled back when
// it ended with err. It answers err, or the end's own error when the read had
// none.
func (r *readRun) end(_ context.Context, err error) error {
	if err != nil {
		if rerr := r.ch.RollBack(); rerr != nil {
			return errors.Join(err, fmt.Errorf("the read of the config could not be rolled back: %w", rerr))
		}
		return err
	}
	if derr := r.ch.Done(); derr != nil {
		return fmt.Errorf("the read of the config could not be journalled: %w", derr)
	}
	return nil
}

// noNote is the step runner's note of a start. The run of the file journal
// begun before the first start is what journals the steps, and a start is not
// journalled one by one, so a note writes nothing and never stops a start.
func noNote(context.Context, plugin.Noted) error { return nil }

// note is noNote, for the steps a read run binds.
func (r *readRun) note(ctx context.Context, n plugin.Noted) error { return noNote(ctx, n) }
