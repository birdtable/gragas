package journeys

import (
	"testing"
	"time"
)

// lap logs how long the caller took, in this throwaway run alone.
func lap(t *testing.T, what string) func() {
	start := time.Now()
	return func() { t.Logf("lap %s: %s", what, time.Since(start).Round(100*time.Millisecond)) }
}
