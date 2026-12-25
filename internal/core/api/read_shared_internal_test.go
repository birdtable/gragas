package coreapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

type countedRuns struct {
	port.FileJournal
	begun, done, rolled int
}

func (c *countedRuns) Begin(model.Root, string, []byte) (port.FileChange, error) {
	c.begun++
	return countedRun{runs: c}, nil
}

type countedRun struct {
	port.FileChange
	runs *countedRuns
}

func (r countedRun) Done() error     { r.runs.done++; return nil }
func (r countedRun) RollBack() error { r.runs.rolled++; return nil }

type stillClock struct{ port.Clock }

func (stillClock) Now() time.Time { return time.Unix(1, 0) }

// Reads side by side have one run, done where all of them ended well and
// rolled back where one failed.
func TestSharedReadHasOneRun(t *testing.T) {
	t.Parallel()
	for name, failure := range map[string]error{"all well": nil, "one failed": errors.New("no")} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runs := &countedRuns{}
			s := newSharedRead(runs, stillClock{}, model.ChangeAsk{}, []string{"a", "b"})
			for range 2 {
				if _, err := s.begin(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			if failure != nil {
				s.fail(failure)
			}
			if err := s.close(context.Background()); err != nil {
				t.Fatal(err)
			}
			want := countedRuns{begun: 1, done: 1}
			if failure != nil {
				want = countedRuns{begun: 1, rolled: 1}
			}
			if *runs != want {
				t.Errorf("runs %+v, want %+v", *runs, want)
			}
		})
	}
}
