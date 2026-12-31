package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hostplugin "github.com/birdtable/gragas/internal/host/plugin"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// hostCalls is what world gives the plugin host from the two stamps that
// change it for a test or a CI run: the time limit of one call (callLimit),
// and, with callReport stamped, done, which the host tells of each call.
type hostCalls struct {
	limit time.Duration
	done  func(hostplugin.Call)
	// say hides listed names in a crashed plugin's log before it is cut.
	say func(log string) string
	// interpreting says that the compiler did not start, and why.
	interpreting func(cause error)
}

// callsOf is hostCalls from the stamps: limit as callLimitOf reads it, and,
// with a report path, a slowestCall that writes the file at it through tree
// and a line of each call to lines. A person's run and every release build
// stamp neither, and print no such line.
func callsOf(tree *hostfs.Tree, lines io.Writer, limit, report string) hostCalls {
	calls := hostCalls{limit: callLimitOf(limit)}
	if report != "" {
		calls.done = (&slowestCall{lines: lines, write: reportTo(tree, report)}).done
	}
	return calls
}

// callLine is what a timed build prints of one call as it ends: the plugin and
// the operation, then the request's target, its round, its digest and its bytes,
// how long the call waited for its module and how long the module ran, each a
// word of its own, "-" for what the operation's request has not.
func callLine(c hostplugin.Call) string {
	round, target, request := "-", "-", "-"
	if c.Round >= 0 {
		round = strconv.Itoa(c.Round)
	}
	if c.Target != "" {
		target = c.Target
	}
	if c.Request != "" {
		request = c.Request
	}
	return fmt.Sprintf("gragas: plugin call: %s %s target=%s round=%s request=%s bytes=%d module=%s took=%s",
		c.Plugin, c.Op, target, round, request, c.Bytes, inMillis(c.Module), inMillis(c.Took))
}

// inMillis is d in milliseconds with one decimal, so every line has one unit.
func inMillis(d time.Duration) string {
	return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
}

// reportLine is the report file's one line, which gragas-dev run-gragas
// reads: the plugin that made the run's slowest call, the operation, and its
// time in nanoseconds, a tab between each. A plugin's name is its bundle's
// folder and an operation a word, so neither holds a tab.
func reportLine(name string, op plugin.Op, took time.Duration) []byte {
	return fmt.Appendf(nil, "%s\t%s\t%d\n", name, op, took.Nanoseconds())
}

// slowestCall prints a line of each plugin call of a run to lines, and keeps
// the slowest: each time a call is the slowest yet, it writes it whole with
// write, so the file names the slowest call however the run ends. A write that
// fails is kept in lost and ends the writes, and nothing else of the run
// changes: each call still has its line, and the file holds the slowest call
// before it, or is not there, which run-gragas says.
type slowestCall struct {
	mu    sync.Mutex
	lines io.Writer
	seen  bool
	took  time.Duration
	write func([]byte) error
	lost  error
}

// done is the host's CallDone.
func (s *slowestCall) done(c hostplugin.Call) {
	s.mu.Lock()
	defer s.mu.Unlock()
	aside(s.lines, callLine(c))
	if s.lost != nil || (s.seen && c.Took <= s.took) {
		return
	}
	s.seen, s.took = true, c.Took
	s.lost = s.write(reportLine(c.Plugin, c.Op, c.Took))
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
