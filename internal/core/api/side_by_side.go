package coreapi

import (
	"runtime"
	"sync"
)

// mostAtOnce is the most jobs sideBySide runs at once: a plugin's call may
// hold 256 MiB, so 4 of them hold 1 GiB, and a rulebook of many plugins takes
// no more of a big machine.
const mostAtOnce = 4

// sideBySide runs job for each of 0 to n-1, at most mostAtOnce at once, or as
// many as there are processors if fewer, and returns once every one has ended. It stops none for
// another's failure: the caller reads the answers in its own order, so the
// failure it states is the first of that order and never the first to happen.
// A ctx the jobs share ends them all. job writes only what is its index's.
func sideBySide(n int, job func(i int)) {
	free := make(chan struct{}, min(mostAtOnce, runtime.GOMAXPROCS(0)))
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
