package main

import (
	"testing"

	"github.com/birdtable/gragas/internal/config"
)

// TestTheWorldsPluginHostCanBeAskedForItsCompiler: compileOf finds the wish on
// the host the world holds, so a project's check runs compiled; a host it did
// not find would leave every check on the interpreter with nothing said.
func TestTheWorldsPluginHostCanBeAskedForItsCompiler(t *testing.T) {
	t.Parallel()
	compile := compileOf(testWorld(t, nil, config.Config{}).Plugins)
	if compile == nil {
		t.Fatal("the world's plugin host has no wish for the compiler")
	}
	if err := compile(); err != nil {
		t.Errorf("Compile before any Open = %v", err)
	}
	if compileOf(nil) != nil {
		t.Error("compileOf of no host is a wish; want none")
	}
}
