package plugin

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestAModuleStaysCompiledUntilTheHostCloses: of two Opens of one bundle the
// first's compiled copy is held past its Close, so the code is not built
// again, and the second compiles and closes a copy of its own, whose call sees
// nothing of the first's. A refused Open holds nothing, the approval is asked
// at each Open, and none is answered after the host's Close.
func TestAModuleStaysCompiledUntilTheHostCloses(t *testing.T) {
	t.Parallel()
	module := stateful().bytes()
	r := newRig(t, manifestOf(t, module), module)
	r.trust.no = true
	if _, err := r.open(t); !errors.Is(err, port.ErrNotApproved) || len(r.host.held) != 0 {
		t.Fatalf("an Open with no approval = %v, holding %d modules; want port.ErrNotApproved and none", err, len(r.host.held))
	}
	r.trust.no = false
	var first *opened
	for i := range 2 {
		p, err := r.open(t)
		if err != nil {
			t.Fatal(err)
		}
		o, ok := p.(*opened)
		if !ok || o.held != (i == 0) || len(r.host.held) != 1 {
			t.Fatalf("Open %d answered %T, the host holding %d modules; want the first's copy held and no other", i+1, p, len(r.host.held))
		}
		if first == nil {
			first = o
		}
		if _, err := p.Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
			t.Fatal(err)
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
	}
	// wazero instantiates a module only while some copy of its code is open.
	if _, err := run(t.Context(), callsWithin(0), first.rt, first.cm, first.least, input{}); err != nil {
		t.Errorf("the held copy after every Close = %v; want it to run", err)
	}
	if err := fresh(r.codec.answers[0], r.codec.answers[1]); err != nil {
		t.Error(err)
	}
	r.trust.no = true
	if _, err := r.open(t); !errors.Is(err, port.ErrNotApproved) {
		t.Errorf("an Open after the approval went = %v; want port.ErrNotApproved", err)
	}
	r.trust.no = false
	if err := r.host.Close(context.WithoutCancel(t.Context())); err != nil {
		t.Fatal(err)
	}
	if _, err := r.open(t); err == nil {
		t.Error("an Open after the host's Close was answered")
	}
}

// TestTwoOpensAtOnceHoldOneCopy: of two Opens of one bundle that run together
// one holds its copy and the other does not. The race detector is what sees a
// lock gone from hold.
func TestTwoOpensAtOnceHoldOneCopy(t *testing.T) {
	t.Parallel()
	module := stateful().bytes()
	r := newRig(t, manifestOf(t, module), module)
	// The rig's judge counts its asks with no lock.
	r.host.cfg.Judge = func(plugin.Tool) error { return nil }
	var got [2]port.Plugin
	var errs [2]error
	var both sync.WaitGroup
	for i := range got {
		both.Go(func() { got[i], errs[i] = r.host.Open(t.Context(), root, standinRef()) })
	}
	both.Wait()
	held := 0
	for i, p := range got {
		o, ok := p.(*opened)
		if errs[i] != nil || !ok {
			t.Fatalf("Open = %T, %v", p, errs[i])
		}
		t.Cleanup(func() { _ = p.Close() })
		if o.held {
			held++
		}
	}
	if held != 1 || len(r.host.held) != 1 {
		t.Errorf("%d of two copies held, the host holding %d modules; want one and one", held, len(r.host.held))
	}
}

// TestAnUnapprovedPluginIsNotCompiled: with the compiler asked for, an Open
// with no approval is refused before the host makes its runtime, so nothing is
// compiled.
// Planted failure: the runtime made and the module compiled ahead of the
// approval.
func TestAnUnapprovedPluginIsNotCompiled(t *testing.T) {
	t.Parallel()
	module := stateful().bytes()
	r := newRig(t, manifestOf(t, module), module)
	if err := r.host.Compile(); err != nil {
		t.Fatal(err)
	}
	r.trust.no = true
	if _, err := r.open(t); !errors.Is(err, port.ErrNotApproved) || r.host.rt != nil || len(r.host.held) != 0 {
		t.Fatalf("an Open with no approval = %v, the runtime made: %t, %d modules held; want port.ErrNotApproved, no runtime and none", err, r.host.rt != nil, len(r.host.held))
	}
}
