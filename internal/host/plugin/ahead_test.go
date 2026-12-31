package plugin

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// opensOf is a rig whose host was asked for the compiler, and one opened plugin
// for each module, by the name beside it, in order.
func opensOf(t *testing.T, modules ...named) (*rig, []*opened) {
	t.Helper()
	r := newRig(t, manifestOf(t, modules[0].wasm), modules[0].wasm)
	r.host.cfg.Judge = func(plugin.Tool) error { return nil } // the rig's counts with no lock
	if err := r.host.Compile(); err != nil {
		t.Fatal(err)
	}
	var out []*opened
	for _, m := range modules {
		ref := model.PluginRef{Name: m.name, Version: "1.0.0"}
		r.bundles.Put(root, ref, manifestOf(t, m.wasm, `"name": "standin"`, `"name": "`+m.name+`"`), m.wasm)
		p, err := r.host.Open(t.Context(), root, ref)
		if err != nil {
			t.Fatal(err)
		}
		o, ok := p.(*opened)
		if !ok {
			t.Fatalf("Open = %T, want *opened", p)
		}
		t.Cleanup(func() { _ = p.Close() })
		out = append(out, o)
	}
	return r, out
}

type named struct {
	name string
	wasm []byte
}

func small() named  { return named{"small", say("ok").bytes()} }
func middle() named { return named{"middle", say(strings.Repeat("a", 500)).bytes()} }
func large() named  { return named{"large", say(strings.Repeat("b", 5000)).bytes()} }
func broken() named { return named{"broken", []byte("no module")} }

// aheadEnded waits until nothing compiles ahead, and ends nothing itself.
func aheadEnded(h *Host) {
	for running := true; running; runtime.Gosched() {
		h.mu.Lock()
		running = h.ahead.end != nil
		h.mu.Unlock()
	}
}

func entriesOf(t *testing.T, o *opened) error {
	t.Helper()
	_, err := o.Entries(t.Context(), plugin.EntriesRequest{})
	return err
}

// TestTheOtherModulesAreCompiledAheadOfTheirCalls: an Open compiles nothing;
// the first call compiles its own module and then has each other opened one
// compiled, once, so their calls compile none.
// Planted failure: no start of compileAhead at a call.
func TestTheOtherModulesAreCompiledAheadOfTheirCalls(t *testing.T) {
	t.Parallel()
	r, o := opensOf(t, small(), middle(), large())
	if r.host.rt != nil || r.host.ahead.end != nil {
		t.Fatal("an Open made the runtime or began to compile ahead")
	}
	if err := entriesOf(t, o[0]); err != nil {
		t.Fatal(err)
	}
	aheadEnded(r.host)
	for _, one := range o[1:] {
		if one.cm == nil || !one.held {
			t.Errorf("%s: compiled %t, held %t; want both ahead of its call", one.manifest.Name, one.cm != nil, one.held)
		}
		if err := entriesOf(t, one); err != nil {
			t.Error(err)
		}
	}
	aheadEnded(r.host)
	if r.host.compiles != 3 {
		t.Errorf("%d compiles of three modules, want 3", r.host.compiles)
	}
}

// TestTheLargestModuleIsCompiledAheadFirst: the longest compile is begun
// first, whatever the order of the Opens, and a closed plugin's never is.
func TestTheLargestModuleIsCompiledAheadFirst(t *testing.T) {
	t.Parallel()
	r, o := opensOf(t, small(), large(), middle())
	if err := o[0].Close(); err != nil {
		t.Fatal(err)
	}
	var got []string
	for {
		_, next := r.host.nextAhead(t.Context())
		if next == nil {
			break
		}
		got = append(got, next.manifest.Name)
		r.host.leaveNow()
	}
	if strings.Join(got, " ") != "large middle" {
		t.Errorf("compiled ahead in the order %q, want large, middle", got)
	}
}

// TestACallGoesBeforeTheModulesCompiledAhead: what compiles ahead gives the
// turn back when a call came while it waited for it, and has it once no call
// wants it.
// Planted failure: keepsTurn keeping the turn it was handed.
func TestACallGoesBeforeTheModulesCompiledAhead(t *testing.T) {
	t.Parallel()
	r, _ := opensOf(t, small())
	h := r.host
	h.turn <- struct{}{}
	h.asks()
	if h.keepsTurn() || len(h.turn) != 0 {
		t.Fatal("the turn was kept for a module ahead of its call while a call wanted it")
	}
	h.asked()
	h.turn <- struct{}{} // the one compile that runs
	won := make(chan bool, 1)
	go func() { won <- h.turnAhead(t.Context()) }()
	h.asks()
	<-h.turn
	select {
	case h.turn <- struct{}{}: // the call's
	case <-won:
		t.Fatal("a module had the turn ahead of its call while another call wanted it")
	}
	<-h.turn
	h.asked()
	if !<-won {
		t.Error("no turn for what compiles ahead once no call wants it")
	}
	<-h.turn
}

// TestAModuleRefusedAheadIsSaidByItsCall: a module that does not compile ahead
// says nothing until a call needs it, which answers what it answers with
// nothing compiled ahead, and compiles it no second time.
// Planted failure: a refusal ahead that is not kept.
func TestAModuleRefusedAheadIsSaidByItsCall(t *testing.T) {
	t.Parallel()
	_, alone := opensOf(t, broken())
	want := entriesOf(t, alone[0])
	if !errors.Is(want, port.ErrNotCompiled) || !errors.Is(want, port.ErrModule) {
		t.Fatalf("the call with nothing ahead = %v; want port.ErrNotCompiled and port.ErrModule", want)
	}
	r, o := opensOf(t, small(), broken())
	if err := entriesOf(t, o[0]); err != nil {
		t.Fatalf("a call beside a module that is refused = %v, want its answer", err)
	}
	aheadEnded(r.host)
	compiles := r.host.compiles
	got := entriesOf(t, o[1])
	if got == nil || got.Error() != want.Error() || !errors.Is(got, port.ErrNotCompiled) || !errors.Is(got, port.ErrModule) {
		t.Errorf("the call = %v; want %v", got, want)
	}
	if compiles != 2 || r.host.compiles != compiles {
		t.Errorf("%d compiles before the call and %d after, want 2 and 2", compiles, r.host.compiles)
	}
}

// faulty is a runtime that compiles, and whose compiled modules make a pass of
// gragas's own panic, which is no panic of the compile (recovered).
type faulty struct{ wazero.Runtime }

func (r faulty) CompileModule(ctx context.Context, wasm []byte) (wazero.CompiledModule, error) {
	cm, err := r.Runtime.CompileModule(ctx, wasm)
	return faultyModule{cm}, err
}

type faultyModule struct{ wazero.CompiledModule }

func (faultyModule) ImportedFunctions() []api.FunctionDefinition { panic("planted fault") }

// TestAPanicAheadIsMetByTheCall: a panic in gragas's own pass over a module that
// compiles ahead ends nothing and leaves the plugin as it was, with no refusal,
// and the call that needs the module meets the same panic, on its own goroutine.
// Planted failure: the panic ahead kept as the module's refusal.
func TestAPanicAheadIsMetByTheCall(t *testing.T) {
	t.Parallel()
	r, o := opensOf(t, small())
	rt, _, err := r.host.runtime(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	r.host.rt = faulty{rt}
	r.host.compileAhead(t.Context())
	aheadEnded(r.host)
	if r.host.compiles != 1 || o[0].cm != nil || o[0].refused != nil {
		t.Fatalf("after the panic ahead: %d compiles, compiled %t, refused %v; want 1 and neither", r.host.compiles, o[0].cm != nil, o[0].refused)
	}
	defer func() {
		if got := recover(); got != "planted fault" {
			t.Errorf("the call met %v, want the panic of the pass", got)
		}
	}()
	t.Errorf("the call = %v, want the panic of the pass", entriesOf(t, o[0]))
}

// TestTheEndStopsWhatCompilesAhead: StopAhead, and a context that ended, stop
// the module that compiles ahead and wait for it. It is not refused, so a call
// could compile it still, and nothing starts after StopAhead.
// Planted failure: StopAhead not ending the work's context.
func TestTheEndStopsWhatCompilesAhead(t *testing.T) {
	t.Parallel()
	r, o := opensOf(t, named{"many", manyBodies()})
	h := r.host
	h.turn <- struct{}{} // so that it waits, whatever the machine's speed
	h.compileAhead(t.Context())
	h.StopAhead()
	<-h.turn
	if h.compiles != 0 || o[0].cm != nil || o[0].refused != nil {
		t.Errorf("%d compiles, compiled %t, refused %v; want none", h.compiles, o[0].cm != nil, o[0].refused)
	}
	h.compileAhead(t.Context())
	if h.ahead.end != nil {
		t.Error("a compile ahead began after StopAhead")
	}

	r, _ = opensOf(t, named{"many", manyBodies()})
	ctx, cancel := context.WithCancel(t.Context())
	r.host.turn <- struct{}{}
	r.host.compileAhead(ctx)
	cancel()
	aheadEnded(r.host)
	<-r.host.turn
	if r.host.compiles != 0 {
		t.Errorf("%d compiles under an ended context, want none", r.host.compiles)
	}
}

// TestAModuleStoppedAsItCompilesAheadIsNotRefused: a compile that StopAhead or
// its plugin's Close stopped while it ran leaves no refusal, and has ended when
// StopAhead returns.
// Planted failure: the stopped compile's end kept as the module's refusal, and
// StopAhead not waiting for the work.
func TestAModuleStoppedAsItCompilesAheadIsNotRefused(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*Host, *opened){
		"the end": func(h *Host, _ *opened) {
			h.StopAhead()
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.ahead.now != nil {
				t.Error("StopAhead returned while a module still compiled ahead")
			}
		},
		"its plugin's Close": func(_ *Host, o *opened) { _ = o.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, o := opensOf(t, named{"many", manyBodies()})
			r.host.compileAhead(t.Context())
			for running := false; !running; runtime.Gosched() {
				r.host.mu.Lock()
				running = r.host.ahead.now != nil || r.host.ahead.end == nil
				r.host.mu.Unlock()
			}
			end(r.host, o[0])
			aheadEnded(r.host)
			if o[0].refused != nil {
				t.Errorf("the stopped module is refused: %v", o[0].refused)
			}
		})
	}
}

// TestACompileAheadEndsWithItsContext: a plugin's Close ends the context its
// module compiles ahead under, and a compile under an ended one leaves neither
// a compiled module nor a refusal.
// Planted failure: notAhead not ending the one that runs, and a compile ahead
// that does not get the context.
func TestACompileAheadEndsWithItsContext(t *testing.T) {
	t.Parallel()
	r, o := opensOf(t, named{"many", manyBodies()}, small())
	one, first := r.host.nextAhead(t.Context())
	if first != o[0] || one.Err() != nil {
		t.Fatalf("the first ahead has the context's end %v, want the largest module and none", one.Err())
	}
	over, cancel := context.WithCancel(t.Context())
	cancel()
	o[0].compileAhead(over)
	if o[0].cm != nil || o[0].refused != nil {
		t.Errorf("under an ended context: compiled %t, refused %v; want neither", o[0].cm != nil, o[0].refused)
	}
	if err := o[0].Close(); err != nil {
		t.Fatal(err)
	}
	if one.Err() == nil {
		t.Error("the plugin's Close left the context of its compile running")
	}
	r.host.leaveNow()
}

// TestKeptAnswersCompileNothingAhead: with the compiler asked for and another
// plugin opened, calls whose answers are kept make no runtime and compile
// neither module.
func TestKeptAnswersCompileNothingAhead(t *testing.T) {
	t.Parallel()
	r, o := opensOf(t, small(), large())
	k := o[0].Keeping(&shelf{has: []byte("kept")})
	if _, err := k.Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Build(t.Context(), plugin.BuildRequest{}); err != nil {
		t.Fatal(err)
	}
	if r.host.rt != nil || r.host.compiles != 0 || r.host.ahead.end != nil {
		t.Errorf("kept answers: the runtime made %t, %d compiles, one ahead %t; want none", r.host.rt != nil, r.host.compiles, r.host.ahead.end != nil)
	}
}

// TestAnswersOfAnEarlierRunLeaveEachModuleToItsCall: where an earlier run kept
// an answer of one opened plugin, a call that none serves compiles its own
// module alone: not the one with answers, nor one with none. With no answer of
// an earlier run, the others are compiled ahead.
// Planted failure: nextAhead not asking answeredBefore.
func TestAnswersOfAnEarlierRunLeaveEachModuleToItsCall(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		before   []string
		compiles int
	}{
		"of none":             {nil, 3},
		"of another":          {[]string{"large"}, 1},
		"of the one it calls": {[]string{"small"}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, o := opensOf(t, small(), middle(), large())
			s := &shelf{before: c.before}
			var keepers []port.Keeper
			for _, one := range o {
				keepers = append(keepers, one.Keeping(s))
			}
			for range 2 {
				if _, err := keepers[0].Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
					t.Fatal(err)
				}
				aheadEnded(r.host)
			}
			if r.host.compiles != c.compiles {
				t.Errorf("%d compiles, want %d", r.host.compiles, c.compiles)
			}
			r.host.turn <- struct{}{} // so that one that starts stays to be seen
			r.host.compileAhead(t.Context())
			r.host.mu.Lock()
			started := r.host.ahead.end != nil
			r.host.mu.Unlock()
			<-r.host.turn
			aheadEnded(r.host)
			if started {
				t.Error("a call began to compile ahead with nothing to compile so")
			}
		})
	}
}

// TestAPluginOpenedLaterWithAnswersEndsWhatCompilesAhead: a plugin that is
// opened while others compile ahead, and has answers of an earlier run, leaves
// itself and those still waiting to their calls.
// Planted failure: nextAhead not asking answeredBefore.
func TestAPluginOpenedLaterWithAnswersEndsWhatCompilesAhead(t *testing.T) {
	t.Parallel()
	r, o := opensOf(t, small(), middle(), large())
	if _, first := r.host.nextAhead(t.Context()); first != o[2] {
		t.Fatal("the control: the largest module is not the first ahead")
	}
	r.host.leaveNow()
	o[1].Keeping(&shelf{before: []string{"middle"}})
	if _, next := r.host.nextAhead(t.Context()); next != nil {
		t.Errorf("%s is compiled ahead, want none", next.manifest.Name)
		r.host.leaveNow()
	}
}

// TestNothingIsCompiledAheadWithNoWishForTheCompiler: a command that did not
// ask for it opens plugins for too little work, so a call compiles its own
// module alone.
func TestNothingIsCompiledAheadWithNoWishForTheCompiler(t *testing.T) {
	t.Parallel()
	r, o := opensOf(t, small(), large())
	r.host.wanted = false
	if err := entriesOf(t, o[0]); err != nil {
		t.Fatal(err)
	}
	aheadEnded(r.host)
	if r.host.compiles != 1 {
		t.Errorf("%d compiles, want 1", r.host.compiles)
	}
}
