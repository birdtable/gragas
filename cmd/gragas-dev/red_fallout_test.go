package main

import "testing"

// A test named as a crash journey, outside internal/journeys: base skips it and crash does not
// reach its package, so no shard runs it.
func TestACrashAtAnyBoundaryLeavesTheRootBeforeOrAfterThePlan(t *testing.T) {}
