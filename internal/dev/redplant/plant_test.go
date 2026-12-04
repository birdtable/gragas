package redplant

import "testing"

// TestMain panics outside any test: the package fails with no failed test of its own.
func TestMain(m *testing.M) {
	panic("planted: a panic outside a test")
}

func TestNothing(t *testing.T) { t.Parallel() }
