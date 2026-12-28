// Package watch runs one piece of work beside a look that may end it, for an
// adapter, which starts no goroutine or ticker of its own (go.concurrency.7).
package watch

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// While runs run, and look every interval beside it and once more after run
// has ended. A look that answers an error, or panics beside run, cancels run's
// context. ended is the
// first such error and nil where every look passed; err is run's own.
func While(ctx context.Context, every time.Duration, run func(context.Context) error, look func() error) (ended, err error) {
	bounded, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	var wg sync.WaitGroup
	// measured: what a fetch of 64 MiB past a 64 KiB bound writes, 33 to 41 MiB with this watch against 64 without it, TestAFetchPastTheBoundIsEndedWhileGitRuns
	wg.Go(func() {
		// a panic of look is answered as its refusal, so run is ended and
		// waited for as for any other
		defer func() {
			if p := recover(); p != nil {
				ended = fmt.Errorf("the look panicked: %v", p)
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
	if ended == nil {
		ended = look()
	}
	return ended, err
}
