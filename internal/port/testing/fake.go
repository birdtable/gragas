// Package porttest is the in-memory stand-ins of internal/port (arch.ports.17),
// so the core and the command tree are tested with no disk, run log or tool.
// It is test-only: only _test.go files import it, and it holds no word of
// any one system. The ports are World's, in world.go; Fake is the run log
// and TOML reader a Process takes beside them.
package porttest

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/port"
)

// Fake is an in-memory run log and a TOML reader. Its zero value is an empty
// run log.
type Fake struct {
	// Runs is every run record opened, in order.
	Runs []*Run
}

// RunLog is f's run log, which keeps every record it opens in Runs.
func (f *Fake) RunLog() port.Runs { return runs{f} }

// TOML is a reader that reads no TOML file and says so.
func (f *Fake) TOML() port.TOML { return tomlReader{} }

type runs struct{ f *Fake }

func (x runs) Begin(path string, argv []string, build string) port.Run {
	r := &Run{Path: path, Argv: argv, Build: build, id: fmt.Sprintf("run-%d", len(x.f.Runs)+1), Code: -1}
	x.f.Runs = append(x.f.Runs, r)
	return r
}

// Run is one run record the fake kept.
type Run struct {
	// Path is the run log the record went to.
	Path    string
	Argv    []string
	Build   string
	Changes []string
	// Code is the exit code Finish closed it with, -1 while it is open.
	Code       int
	Word, What string
	id         string
}

// ID is the run's id: run-1 for the first run of a Fake.
func (r *Run) ID() string { return r.id }

// Change keeps line.
func (r *Run) Change(line string) { r.Changes = append(r.Changes, line) }

// Finish closes the record.
func (r *Run) Finish(code int, word, what string) { r.Code, r.Word, r.What = code, word, what }

// Err is nil: the fake's record is always written.
func (r *Run) Err() error { return nil }

// tomlReader is a reader no test has a TOML file for: it says so, and reads
// nothing, so a check that reaches it reports the file as unreadable.
type tomlReader struct{}

func (tomlReader) Read([]byte) (map[string]any, error) {
	return nil, errors.New("the fake reads no TOML")
}
