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
	// measured: what a fetch of 64 MiB past a 64 KiB bound writes, 33 to 41 MiB with this watch against 64 without it, TestAFetchPastTheBoundIsEndedWhileGitRuns
	wg.Go(func() {
		// run is ended, so it is waited for before the panic goes on
		defer func() {
			if v := recover(); v != nil {
				buf := make([]byte, maxStack)
				panicked = &lookPanic{value: v, stack: buf[:runtime.Stack(buf, false)]}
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
