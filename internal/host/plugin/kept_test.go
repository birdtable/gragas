package plugin

import (
	"context"
	"errors"
	"strings"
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

// TestTwoOpensAtOnceHoldOneCopy: of two plugins of one bundle that compile
// together one holds its copy and the other does not. The race detector is what
// sees a lock gone from hold.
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
		both.Go(func() {
			got[i], errs[i] = r.host.Open(t.Context(), root, standinRef())
			if o, ok := got[i].(*opened); ok && errs[i] == nil {
				errs[i] = o.ready(t.Context())
			}
		})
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

// TestAPluginIsCompiledAtItsFirstCallAlone: an Open compiles nothing and makes
// no runtime; of two plugins the one called is compiled once, however often it
// is called, and the one never called is never compiled.
// Planted failure: Open compiling the module.
func TestAPluginIsCompiledAtItsFirstCallAlone(t *testing.T) {
	t.Parallel()
	module := stateful().bytes()
	r := newRig(t, manifestOf(t, module), module)
	var two [2]port.Plugin
	for i := range two {
		p, err := r.host.Open(t.Context(), root, standinRef())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = p.Close() })
		two[i] = p
	}
	if r.host.compiles != 0 || r.host.rt != nil {
		t.Fatalf("two Opens with no call compiled %d times, the runtime made: %t; want none and no runtime", r.host.compiles, r.host.rt != nil)
	}
	for range 2 {
		if _, err := two[0].Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	if r.host.compiles != 1 {
		t.Errorf("two calls of one of two plugins compiled %d times, want 1", r.host.compiles)
	}
}

// TestAModuleThatCannotCompileIsNamedAtItsCall: Open passes it, and the call
// is refused with the plugin's name and port.ErrModule. A compile whose ctx
// ended leaves no refusal behind, and a refused module is compiled no second time.
// Planted failure: the refusal not kept, or an ended ctx kept as one.
func TestAModuleThatCannotCompileIsNamedAtItsCall(t *testing.T) {
	t.Parallel()
	module := []byte("no module")
	r := newRig(t, manifestOf(t, module), module)
	p, err := r.host.Open(t.Context(), root, standinRef())
	if err != nil {
		t.Fatalf("Open = %v, want a plugin", err)
	}
	t.Cleanup(func() { _ = p.Close() })
	ended, end := context.WithCancel(t.Context())
	end()
	// a call answers an ended ctx before it compiles, so compile is asked itself,
	// with the turn taken: with it free, compile may take it over the ended ctx
	o, ok := p.(*opened)
	if !ok {
		t.Fatalf("Open = %T, want *opened", p)
	}
	r.host.turn <- struct{}{}
	err = o.compile(ended)
	<-r.host.turn
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a compile on an ended ctx = %v, want context.Canceled", err)
	}
	name := "the plugin " + standinRef().Name + " " + standinRef().Version + " could not be opened: "
	compiles := 0
	for call := range 2 {
		_, err = p.Entries(t.Context(), plugin.EntriesRequest{})
		if !errors.Is(err, port.ErrModule) || !strings.HasPrefix(err.Error(), name) {
			t.Errorf("call %d = %v, want port.ErrModule, beginning %q", call, err, name)
		}
		if call == 0 {
			compiles = r.host.compiles
		}
	}
	if r.host.compiles != compiles {
		t.Errorf("%d compiles after the second call, want %d", r.host.compiles, compiles)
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
