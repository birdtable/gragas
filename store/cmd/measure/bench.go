package main

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"time"
)

// bench is the time half of the G15 measurement, for a quiet runner:
//
//	measure bench <fixture dir> <copy db> [runs]
//
// It runs each case as a fresh process, the way the real command runs, and
// prints the median and worst wall time of the runs, for the process floor
// (none), explain over the JSON lines, explain over the copy and find over the
// copy. The budget is 100 ms for each explain. Peak memory is not read here
// (that is operating-system code, which gragas has none of): the caller wraps
// each case in the system's own meter, such as /usr/bin/time -l (macOS) or
// -v (Linux), against the 64 MB budget.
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
	fmt.Printf("%d runs each\n", runs)
	for _, c := range cases {
		var times []time.Duration
		for range runs {
			cmd := exec.Command(self, c.args...)
			start := time.Now()
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("%s: %w", c.name, err)
			}
			times = append(times, time.Since(start))
		}
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
		fmt.Printf("%-24s median %7.1f ms   worst %7.1f ms\n", c.name,
			float64(times[len(times)/2].Microseconds())/1000, float64(times[len(times)-1].Microseconds())/1000)
	}
	return nil
}
