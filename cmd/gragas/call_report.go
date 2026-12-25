package main

import (
	"fmt"
	"path/filepath"
	"sync"
	"time"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// hostCalls is what world gives the plugin host from the two stamps that
// change it for a test or a CI run: the time limit of one call (callLimit),
// and, with callReport stamped, done, which the host tells each call's time.
type hostCalls struct {
	limit time.Duration
	done  func(name string, op plugin.Op, took time.Duration)
	// say hides listed names in a crashed plugin's log before it is cut.
	say func(log string) string
}

// callsOf is hostCalls from the stamps: limit as callLimitOf reads it, and,
// with a report path, a slowestCall that writes the file at it through tree.
// A person's run and every release build stamp neither.
func callsOf(tree *hostfs.Tree, limit, report string) hostCalls {
	calls := hostCalls{limit: callLimitOf(limit)}
	if report != "" {
		calls.done = (&slowestCall{write: reportTo(tree, report)}).done
		// TRIAL (never lands): a tool's run is a line too.
		tool.TrialRan = func(name string, took time.Duration) { calls.done(name, plugin.Op("tool"), took) }
	}
	return calls
}

// reportLine is the report file's one line, which gragas-dev run-gragas
// reads: the plugin that made the run's slowest call, the operation, and its
// time in nanoseconds, a tab between each. A plugin's name is its bundle's
// folder and an operation a word, so neither holds a tab.
func reportLine(name string, op plugin.Op, took time.Duration) []byte {
	// TRIAL (never lands): then the start and the end, in ms from this
	// process's start.
	end := time.Since(trialStarted)
	return fmt.Appendf(nil, "%s\t%s\t%d\t%d\t%d\n", name, op, took.Nanoseconds(), (end - took).Milliseconds(), end.Milliseconds())
}

var trialStarted = time.Now()

// slowestCall keeps a run's slowest plugin call, and each time a call is the
// slowest yet, writes it whole with write, so the file names the slowest call
// however the run ends. A write that fails is kept in lost and ends the
// writes, and nothing else of the run changes: the file then holds the
// slowest call before it, or is not there, which run-gragas says.
type slowestCall struct {
	mu    sync.Mutex
	all   []byte
	write func([]byte) error
	lost  error
}

// done is the host's CallDone.
func (s *slowestCall) done(name string, op plugin.Op, took time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// TRIAL (never lands): every line is kept, not only the slowest.
	if s.lost != nil {
		return
	}
	s.all = append(s.all, reportLine(name, op, took)...)
	s.lost = s.write(s.all)
}

// reportTo is the write of the file at path: its folder opened as a root of
// tree, and the file replaced whole there by host/fs's Writer.
func reportTo(tree *hostfs.Tree, path string) func([]byte) error {
	return func(b []byte) error {
		root, err := tree.Open(filepath.Dir(path))
		if err != nil {
			return fmt.Errorf("tree open: %w", err)
		}
		return hostfs.Writer{Tree: tree}.Replace(root, filepath.Base(path), b)
	}
}
