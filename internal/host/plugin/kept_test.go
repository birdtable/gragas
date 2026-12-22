package plugin

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestAModuleIsCompiledOnceAndItsCallsShareNothing: two Opens of one bundle
// hold one compiled module, which the first plugin's Close leaves in place, and
// the second's call sees nothing of the first's. The approval is asked at each
// Open, and Close of the host drops what it kept.
func TestAModuleIsCompiledOnceAndItsCallsShareNothing(t *testing.T) {
	t.Parallel()
	module := stateful().bytes()
	r := newRig(t, manifestOf(t, module), module)
	var held [2]*opened
	for i := range held {
		p, err := r.open(t)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
			t.Fatal(err)
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		o, ok := p.(*opened)
		if !ok {
			t.Fatalf("Open answered %T", p)
		}
		held[i] = o
	}
	if held[0].cm != held[1].cm {
		t.Error("two Opens of one bundle compiled its module twice")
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
		t.Error("an Open after the host's Close handed out a module")
	}
}
