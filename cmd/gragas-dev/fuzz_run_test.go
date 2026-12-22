package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestGoTestIsRedOnAFailedOrAnEndedRun holds that a go test which fails, and one ended at its
// timeout, each come back as an error, the failed one with what it printed.
func TestGoTestIsRedOnAFailedOrAnEndedRun(t *testing.T) {
	out, err := goTest(t.Context(), os.Environ(), t.TempDir(), time.Minute, []string{"./nothing"})
	if err == nil || !strings.Contains(err.Error(), "exit status") || out == "" {
		t.Errorf("a failed go test: err %v, output %q", err, out)
	}
	if _, err := goTest(t.Context(), os.Environ(), t.TempDir(), time.Nanosecond, []string{"./nothing"}); err == nil || strings.Contains(err.Error(), "exit status") {
		t.Errorf("a go test past its timeout: err %v", err)
	}
}
