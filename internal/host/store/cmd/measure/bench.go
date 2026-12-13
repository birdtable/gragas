package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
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
func bench(ctx context.Context, out io.Writer, dir, db string, runs int) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("measure: the program's own path: %w", err)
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
	if _, err := fmt.Fprintf(out, "%d runs each\n", runs); err != nil {
		return fmt.Errorf("measure: %w", err)
	}
	for _, c := range cases {
		var times []time.Duration
		for range runs {
			start := time.Now() //nolint:forbidigo // arch.ports.1: a dev tool times its own subprocess; there is no Clock port in store/
			// The program is this binary, started again to be timed as a cold process; go-proc's
			// package is barred outside internal/host/tool (arch.ports.6), and store/ is its own module.
			cmd := exec.CommandContext(ctx, self, c.args...) //nolint:forbidigo,gosec // cli.process.1, G204: the program is this binary's own path, its arguments are this tool's fixed cases
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("%s: %w: %s", c.name, err, out)
			}
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		if _, err := fmt.Fprintf(out, "%-24s median %7.1f ms   worst %7.1f ms\n", c.name,
			float64(times[len(times)/2].Microseconds())/1000, float64(times[len(times)-1].Microseconds())/1000); err != nil {
			return fmt.Errorf("measure: %w", err)
		}
	}
	return nil
}
