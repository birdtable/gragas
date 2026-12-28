package plugin

import (
	"runtime"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAHostGivesEachCompileItsWorkers: a host compiles as many modules at
// once as have their compileWorkers each, one on fewer processors and never
// more than compilesAtOnce.
func TestAHostGivesEachCompileItsWorkers(t *testing.T) {
	t.Parallel()
	for procs, want := range map[int]int{1: 1, 2: 1, 3: 1, 4: 2, 5: 2, 8: 2, 64: 2} {
		if got := turns(procs); got != want {
			t.Errorf("turns(%d) = %d; want %d", procs, got, want)
		}
	}
	r := newRig(t, manifestOf(t, spinning().bytes()), spinning().bytes())
	if got, want := cap(r.host.turn), turns(runtime.GOMAXPROCS(0)); got != want {
		t.Errorf("a host has %d turns; want %d", got, want)
	}
}

// TestACompileDoesNotWaitWhileATurnIsFree: with one compile holding a turn of
// two, another module is compiled.
func TestACompileDoesNotWaitWhileATurnIsFree(t *testing.T) {
	t.Parallel()
	module := spinning().bytes()
	r := newRig(t, manifestOf(t, module), module)
	r.host.turn = make(chan struct{}, turns(2*compileWorkers))
	if cap(r.host.turn) < 2 {
		t.Fatalf("%d turns on %d processors; want 2", cap(r.host.turn), 2*compileWorkers)
	}
	r.host.turn <- struct{}{}
	tr, err := r.host.Try(t.Context(), plugin.Tool{}, module)
	if err != nil {
		t.Fatal(err)
	}
	if err := tr.Close(); err != nil {
		t.Fatal(err)
	}
}
