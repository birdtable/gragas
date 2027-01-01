package coreapi

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// folders is a Sandbox that sees whether two folders were ever there at once.
// A release waits for the second folder, as long as wait.
type folders struct {
	port.Sandbox
	wait time.Duration
	both chan struct{}
	mu   sync.Mutex
	live int
}

func (f *folders) Prepare(_ context.Context, p model.Prepare) (model.Scratch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.live++; f.live == 2 {
		close(f.both)
	}
	return model.Scratch{Dir: "/scratch/1", Level: p.Level}, nil
}

func (f *folders) Release(model.Scratch) error {
	select {
	case <-f.both:
	case <-time.After(f.wait):
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.live--
	return nil
}

// loadsNothing is a plugin whose tool's config loads no code.
type loadsNothing struct{ port.Plugin }

func (loadsNothing) Manifest() plugin.Tool { return plugin.Tool{} }

// unbound is a Steps that binds nothing, so a read ends at once.
type unbound struct{ port.Steps }

func (unbound) Bind(context.Context, plugin.Scope) (port.StepRunner, error) {
	return nil, errors.New("no program here")
}

// TestReadsBehindTheBlockGoApart: behind the network block only two sandboxed
// reads are ever there at once, from the folder's making to its release;
// without it any two are. A read of the project is the sandboxed one.
func TestReadsBehindTheBlockGoApart(t *testing.T) {
	t.Parallel()
	// long enough for the second read to come, where nothing holds it
	const short, long = 300 * time.Millisecond, 20 * time.Second
	for _, c := range []struct {
		name          string
		blocked       bool
		first, second bool // of the project
		together      bool
	}{
		{"an isolated and a sandboxed read", true, false, true, false},
		{"two isolated reads", true, false, false, false},
		{"two sandboxed reads", true, true, true, true},
		{"two isolated reads with no block", false, false, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := &folders{wait: short, both: make(chan struct{})}
			if c.together {
				f.wait = long
			}
			reads := NewReads(porttest.NewWorld(t).Ports().Lock)
			reads.Blocked = c.blocked
			var wg sync.WaitGroup
			for _, project := range []bool{c.first, c.second} {
				wg.Go(func() {
					r := pluginRead{sandbox: f, steps: unbound{}, writer: porttest.NewWorld(t).Ports().Writer, project: project, reads: reads}
					if _, err := r.entries(t.Context(), loadsNothing{}, "lint-a", plugin.TargetSource, "", nil); err == nil {
						t.Error("the read ended well with no program")
					}
				})
			}
			wg.Wait()
			together := false
			select {
			case <-f.both:
				together = true
			default:
			}
			if together != c.together {
				t.Errorf("there at once = %t, want %t", together, c.together)
			}
		})
	}
}

func (*folders) Floor() model.Level { return model.Isolated }
