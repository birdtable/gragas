package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"syscall"
	"time"
)

// bench is the G15 measurement in one command, for a quiet runner:
//
//	measure bench <fixture dir> <copy db> [runs]
//
// It runs each case as a fresh process, the way the real command runs, and
// prints the median wall time and the largest peak memory of the runs, for
// the process floor (none), explain over the JSON lines, explain over the copy
// and find over the copy. The budget is 100 ms and 64 MB for each explain.
// Unix only: it reads the child's rusage.
func bench(dir, db string, runs int) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cases := []struct {
		name string
		args []string
	}{
		{"floor (start and exit)", []string{"none"}},
		{"explain, JSON lines", []string{"files", dir, "internal/aaa/bbb/x.go"}},
		{"explain, DuckDB copy", []string{"db", db, "internal/aaa/bbb/x.go"}},
		{"find, DuckDB copy", []string{"find", db, "abc"}},
	}
	fmt.Printf("%d runs each, %s/%s, %d cpus\n", runs, runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
	for _, c := range cases {
		var times []time.Duration
		var peak int64
		for range runs {
			cmd := exec.Command(self, c.args...)
			start := time.Now()
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("%s: %w", c.name, err)
			}
			times = append(times, time.Since(start))
			if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
				rss := int64(ru.Maxrss)
				if runtime.GOOS != "darwin" {
					rss *= 1024 // linux reports KB, darwin bytes
				}
				peak = max(peak, rss)
			}
		}
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
		fmt.Printf("%-24s median %7.1f ms   worst %7.1f ms   peak %6.1f MB\n", c.name,
			float64(times[len(times)/2].Microseconds())/1000, float64(times[len(times)-1].Microseconds())/1000, float64(peak)/1e6)
	}
	return nil
}
