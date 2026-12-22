package plugin

import (
	"context"
	"errors"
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
	if _, err := run(t.Context(), callsWithin(0), first.rt, first.cm, first.least, nil); err != nil {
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
