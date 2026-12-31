package plugin

import (
	"context"
	"slices"
)

// ahead is what a host needs to compile the modules of its opened plugins
// before a call asks for them. The host's mu is held over every field.
type ahead struct {
	// waiting is the opened plugins whose modules may still be compiled ahead.
	waiting []*opened
	// asking counts the calls that wait for the host's turn or have it. idle is
	// closed as the last of them ends, and nil while there is none.
	asking int
	idle   chan struct{}
	// now is the plugin whose module compiles ahead, and leave ends that one
	// compile.
	now   *opened
	leave context.CancelFunc
	// stop ends the goroutine that compiles ahead, and done is closed once it
	// has ended. Both are nil while none runs.
	stop context.CancelFunc
	done chan struct{}
	// again is that an earlier run kept an answer of an opened plugin's module,
	// after which nothing is compiled ahead in this one.
	again bool
	// over is that StopAhead was called, after which nothing starts.
	over bool
}

// asks counts a call that wants the turn, which goes before every module that
// is still to be compiled ahead.
func (h *Host) asks() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ahead.asking == 0 {
		h.ahead.idle = make(chan struct{})
	}
	h.ahead.asking++
}

// asked ends what asks began, once the call has given the turn back.
func (h *Host) asked() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ahead.asking--
	if h.ahead.asking == 0 {
		close(h.ahead.idle)
		h.ahead.idle = nil
	}
}

// compileAhead compiles the modules of the opened plugins beside the calls,
// one after the other, in a goroutine that ends when none is left, when ctx
// does or at StopAhead. A call asks for it once its own module is ready, so a
// command whose every answer was kept compiles nothing. It does so only where
// Compile was asked for: any other command opens plugins for too little work.
// Nor does it where an earlier run kept answers of an opened module: one with
// answers kept is probably served by them, and one with none probably was not
// asked then either, so each is left to its own call.
// It opens nothing: what it compiles was judged and approved at its Open.
func (h *Host) compileAhead(ctx context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := &h.ahead
	if !h.wanted || a.over || a.again || a.done != nil || len(a.waiting) == 0 {
		return
	}
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	a.stop, a.done = stop, done
	// measured: check of a new TypeScript project waited 12.3 s of its 26.2 s for modules compiled at their first calls, hosted 4-processor run 52906146479
	go func() {
		defer close(done)
		defer stop()
		for h.oneAhead(ctx) {
		}
	}()
}

// answeredBefore is whether an earlier run kept an answer of the module of a
// plugin opened so far. h.mu is held.
func (h *Host) answeredBefore() bool {
	a := &h.ahead
	a.again = a.again || slices.ContainsFunc(a.waiting, func(o *opened) bool {
		return o.answers != nil && o.answers.Answered(o.manifest)
	})
	return a.again
}

// oneAhead compiles the next module ahead, and is whether there may be another.
func (h *Host) oneAhead(ctx context.Context) bool {
	if !h.turnAhead(ctx) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.ahead.stop, h.ahead.done = nil, nil
		return false
	}
	defer func() { <-h.turn }()
	one, o := h.nextAhead(ctx)
	if o == nil {
		return false
	}
	defer h.leaveNow()
	o.compileAhead(one)
	return true
}

// turnAhead takes the host's turn when no call wants it, and is false when ctx
// ended first. A call that comes while it waits for the turn goes before it.
func (h *Host) turnAhead(ctx context.Context) bool {
	for ctx.Err() == nil {
		if idle := h.untilIdle(); idle != nil {
			select {
			case <-idle:
			case <-ctx.Done():
			}
			continue
		}
		select {
		case h.turn <- struct{}{}:
		case <-ctx.Done():
			return false
		}
		if h.keepsTurn() {
			return true
		}
	}
	return false
}

// keepsTurn is whether what compiles ahead may use the turn it was handed: it
// gives it back to a call that came while it waited.
func (h *Host) keepsTurn() bool {
	if h.untilIdle() == nil {
		return true
	}
	<-h.turn
	return false
}

// untilIdle is closed once no call wants the turn, and nil when none does.
func (h *Host) untilIdle() chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ahead.idle
}

// nextAhead takes the largest module still waiting, since it is the longest
// wait for the call that needs it, with a context that its plugin's Close
// ends. It passes over one whose bytes the host already holds compiled. With
// none left, or once a plugin is opened that an earlier run kept answers of, it
// is nil, and the goroutine that asked has ended.
func (h *Host) nextAhead(ctx context.Context) (context.Context, *opened) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := &h.ahead
	again := h.answeredBefore()
	a.waiting = slices.DeleteFunc(a.waiting, func(o *opened) bool {
		_, held := h.held[o.sum]
		return held
	})
	if again || len(a.waiting) == 0 {
		a.stop, a.done = nil, nil
		return ctx, nil
	}
	at := 0
	for i, o := range a.waiting {
		if o.size > a.waiting[at].size {
			at = i
		}
	}
	a.now = a.waiting[at]
	a.waiting = slices.Delete(a.waiting, at, at+1)
	ctx, a.leave = context.WithCancel(ctx)
	return ctx, a.now
}

// leaveNow ends what nextAhead began.
func (h *Host) leaveNow() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ahead.leave()
	h.ahead.now, h.ahead.leave = nil, nil
}

// notAhead takes a plugin that closes from what is compiled ahead, and ends the
// compile of its module where that is the one that runs.
func (h *Host) notAhead(o *opened) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := &h.ahead
	a.waiting = slices.DeleteFunc(a.waiting, func(w *opened) bool { return w == o })
	if a.now == o {
		a.leave()
	}
}

// StopAhead ends the compile that runs ahead of its call, waits for it, and
// lets no other start. Where the system refused the compiler, the module is
// read for the interpreter, which no context stops: it waits for that whole
// module. A command calls it as it ends, however it ended, and
// Close does before it frees the runtime.
func (h *Host) StopAhead() {
	h.mu.Lock()
	h.ahead.over = true
	stop, done := h.ahead.stop, h.ahead.done
	h.mu.Unlock()
	if done == nil {
		return
	}
	stop()
	<-done
}

// compileAhead compiles o's module before a call needs it, under the host's
// turn, which the caller has. A module that is refused says nothing here: the
// refusal is kept, and the first call that needs the module answers it
// (opened.compile). A call that has o's lock compiles the module itself, and
// waiting for it here, with the turn it waits for, would hold both for good.
func (o *opened) compileAhead(ctx context.Context) {
	if !o.mu.TryLock() {
		return
	}
	defer o.mu.Unlock()
	// A panic on this goroutine would end the program past every defer of the
	// command's. o is left as it was, so the first call that needs the module
	// meets it again, where the command says it. A panic in a compile worker is
	// not caught here either (recovered): it ends the program, though no call
	// may ever need this module.
	defer func() {
		if recover() != nil {
			return
		}
	}()
	if o.closed.Load() {
		return
	}
	if err := o.compiled(ctx, o.host.inThisTurn); err != nil {
		return // kept in o.refused, for the first call to answer
	}
	o.host.holds(o)
}
