package fs

// The adapter of port.Runs: the record of every run that writes, one JSON
// line in the run log, through go-run's runlog. This is the one file that
// imports runlog. Since go-run v0.5.0 a line holds no version: the build is
// gragas's own field, under the line's extra. Nothing in gragas reads the log
// back (only runs_test.go), and a gragas at go-run v0.1.4 refuses these lines,
// which carry no version 3.

import (
	"fmt"

	"github.com/birdtable/go-run/runlog"

	"github.com/birdtable/gragas/internal/port"
)

// Runs fills port.Runs.
type Runs struct{}

// Begin opens a run's record in the log at path, the build under the
// record's own field build. A record that could not be opened says so at Err.
func (Runs) Begin(path string, argv []string, build string) port.Run {
	h, err := runlog.Log{Path: path}.Begin(argv, map[string]any{"build": build})
	return &record{h: h, err: err}
}

// record is one run's runlog handle, filling port.Run. A nil handle, from a
// Begin that failed, records nothing.
type record struct {
	h   *runlog.Handle
	err error
}

// ID is the run's id, "" when it has no record.
func (r *record) ID() string { return r.h.ID() }

// Change records one change the run made.
func (r *record) Change(line string) { r.h.Change(line) }

// Finish writes the closing line; what it could not write is Err.
func (r *record) Finish(code int, word, what string) {
	if err := r.h.Finish(code, word, what); err != nil && r.err == nil {
		r.err = err
	}
}

// Err is the first failure to open or write the record.
func (r *record) Err() error {
	if r.err != nil {
		return r.err
	}
	if err := r.h.Err(); err != nil {
		return fmt.Errorf("run record: %w", err)
	}
	return nil
}
