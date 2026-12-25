package coreapi

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// sharedRead is the one run of the file journal of reads that go side by side:
// a root holds one open run, and a read writes no file, so one run says of
// them what one each would. The first read that needs it begins it, close ends
// it once every read has ended, and it is rolled back where any of them
// failed.
type sharedRead struct {
	fj    port.FileJournal
	clock port.Clock
	ask   model.ChangeAsk
	// tools names the tools read, for the run's record.
	tools string

	mu     sync.Mutex
	run    *readRun
	failed error
}

func newSharedRead(fj port.FileJournal, clock port.Clock, ask model.ChangeAsk, tools []string) *sharedRead {
	return &sharedRead{fj: fj, clock: clock, ask: ask, tools: strings.Join(tools, " ")}
}

// begin answers the run, begun where it is not yet. A journal that refuses it
// is each read's own to hear, so the next read asks again.
func (s *sharedRead) begin(ctx context.Context) (*readRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != nil {
		return s.run, nil
	}
	run, err := beginReadRun(ctx, s.fj, s.clock, s.ask, s.tools)
	if err != nil {
		return nil, err
	}
	s.run = run
	return run, nil
}

// fail keeps the first failure of a read, which close rolls the run back for.
func (s *sharedRead) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed == nil {
		s.failed = err
	}
}

// close ends the run, where one was begun. Its caller has waited for every
// read, so no program of one is running. The reads' own errors are theirs: it
// answers only that the run's end could not be written.
func (s *sharedRead) close(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return nil
	}
	run := s.run
	s.run = nil
	if s.failed == nil {
		return run.end(ctx, nil)
	}
	if err := run.ch.RollBack(); err != nil {
		return fmt.Errorf("the read of the config could not be rolled back: %w", err)
	}
	return nil
}
