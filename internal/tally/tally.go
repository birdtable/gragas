// Package tally appends one line a timed step to the file GRAGAS_TIMING_FILE
// names. It is for a measurement on a branch that is never merged.
package tally

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// path is the file the lines go to; a build stamps it, since gragas runs in an
// emptied environment.
var path string

// Start answers a func that writes what took how long since Start, and the
// most memory this process has held by then.
func Start(kind, what string) func() {
	if path == "" {
		return func() {}
	}
	from := time.Now()
	return func() {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		defer func() { _ = f.Close() }()
		_, _ = fmt.Fprintf(f, "%d\t%d\t%d\t%s\t%s%s\n", os.Getpid(), from.UnixMicro(), time.Since(from).Microseconds(), kind, what, peak())
	}
}

// peak is " peak=N kB", the high water of this process's resident memory as
// Linux keeps it, and empty where there is none to read.
func peak() string {
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(status), "\n") {
		if n, ok := strings.CutPrefix(line, "VmHWM:"); ok {
			return " peak=" + strings.TrimSpace(n)
		}
	}
	return ""
}
