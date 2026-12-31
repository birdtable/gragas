// Package watch runs one piece of work beside a look that may end it, for an
// adapter, which starts no goroutine or ticker of its own (go.concurrency.7).
package watch

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"
)

// lookPanic is the panic of a look beside run, carried to While's caller, with
// the stack of the goroutine it happened on.
type lookPanic struct {
	value any
	stack []byte
}

// String is what the root's recover says of it.
func (p *lookPanic) String() string { return fmt.Sprintf("%v\n\n%s", p.value, p.stack) }

// maxStack bounds the stack a lookPanic keeps.
const maxStack = 64 << 10

// keptStack is the stack of this goroutine as trace writes it, cut at maxStack.
func keptStack(trace func(buf []byte, all bool) int) []byte {
	buf := make([]byte, maxStack)
	return buf[:trace(buf, false)]
}

// While runs run, and look every interval beside it and once more after run
// has ended. A look that answers an error, or panics beside run, cancels run's
// context. ended is the first such error and nil where every look passed; err
// is run's own. A panic of look is no answer: it is carried to the caller,
// where the program's one recover answers it (a recover sees its own goroutine
// alone), once run has ended.
func While(ctx context.Context, every time.Duration, run func(context.Context) error, look func() error) (ended, err error) {
	bounded, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	var wg sync.WaitGroup
	var panicked *lookPanic
	// measured: what a fetch of 64 MiB past a 64 KiB bound has written once ended, under 3 MiB with a look every 10 ms against 64 without one, TestAFetchPastTheBoundIsEndedWhileGitRuns
	wg.Go(func() {
		// run is ended, so it is waited for before the panic goes on
		defer func() {
			if v := recover(); v != nil {
				panicked = &lookPanic{value: v, stack: keptStack(runtime.Stack)}
				stop()
			}
		}()
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				if ended = look(); ended != nil {
					stop()
					return
				}
			}
		}
	})
	func() {
		// deferred, so a run that panics leaves no goroutine either
		defer func() {
			close(done)
			wg.Wait()
		}()
		err = run(bounded)
	}()
	if panicked != nil {
		panic(panicked)
	}
	if ended == nil {
		ended = look()
	}
	return ended, err
}
