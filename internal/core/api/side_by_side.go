package coreapi

import (
	"runtime"
	"sync"
)

// sideBySide runs job for each of 0 to n-1, at most as many at once as there
// are processors, and returns once every one has ended. It stops none for
// another's failure: the caller reads the answers in its own order, so the
// failure it states is the first of that order and never the first to happen.
// A ctx the jobs share ends them all. job writes only what is its index's.
func sideBySide(n int, job func(i int)) {
	free := make(chan struct{}, runtime.GOMAXPROCS(0))
	var all sync.WaitGroup
	for i := range n {
		free <- struct{}{}
		all.Go(func() {
			defer func() { <-free }()
			job(i)
		})
	}
	all.Wait()
}
