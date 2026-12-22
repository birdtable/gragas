package coreapi

import (
	"fmt"
	"runtime"
	"sync"
)

// mostAtOnce is the most jobs sideBySide runs at once: a plugin's call may
// hold 256 MiB, so 4 of them hold 1 GiB of linear memory, whatever the
// machine and the number of plugins.
const mostAtOnce = 4

// jobPanic is a job's panic carried to sideBySide's caller, with the stack of
// the goroutine it happened on.
type jobPanic struct {
	value any
	stack []byte
}

// String is what the root's recover says of it.
func (p *jobPanic) String() string { return fmt.Sprintf("%v\n\n%s", p.value, p.stack) }

// maxStack bounds the stack a jobPanic keeps.
const maxStack = 64 << 10

// sideBySide runs job for each of 0 to n-1, at most mostAtOnce at once, or as
// many as there are processors if fewer, and returns once every one has ended.
// It stops none for another's failure: the caller reads the answers in its own
// order, so the failure it states is the first of that order and never the
// first to happen. A ctx the jobs share ends them all. job writes only what is
// its index's. A job's panic is carried to the caller, where the program's one
// recover answers it (a recover sees its own goroutine alone): the first by
// index is the one raised.
func sideBySide(n int, job func(i int)) {
	free := make(chan struct{}, min(mostAtOnce, runtime.GOMAXPROCS(0)))
	panics := make([]*jobPanic, n)
	var all sync.WaitGroup
	for i := range n {
		free <- struct{}{}
		all.Go(func() {
			defer func() { <-free }()
			defer func() {
				if v := recover(); v != nil {
					buf := make([]byte, maxStack)
					panics[i] = &jobPanic{value: v, stack: buf[:runtime.Stack(buf, false)]}
				}
			}()
			job(i)
		})
	}
	all.Wait()
	for _, p := range panics {
		if p != nil {
			panic(p)
		}
	}
}
