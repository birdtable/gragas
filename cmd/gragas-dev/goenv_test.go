package main

import (
	"slices"
	"testing"
)

// The host's own go runs have cgo on: the store links DuckDB through cgo, and
// a run with it off cannot list or build the store. Planted failure: goEnv
// goes back to CGO_ENABLED=0, or drops the variable and leaves the caller's.
func TestTheGoEnvRunsWithCgoOn(t *testing.T) {
	t.Parallel()
	env := goEnv()
	if !slices.Contains(env, "CGO_ENABLED=1") {
		t.Errorf("goEnv is %v, want CGO_ENABLED=1 in it", env)
	}
	if slices.Contains(env, "CGO_ENABLED=0") {
		t.Errorf("goEnv is %v, and it turns cgo off", env)
	}
}
