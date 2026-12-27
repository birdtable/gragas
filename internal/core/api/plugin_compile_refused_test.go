package coreapi_test

import (
	"fmt"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestACompileOverItsTimeRefusesThePlugin: a module whose compile went past its
// deadline is refused as any module the host could not open; a call over its
// time stays a failure. Risk: a slow compile reads as a broken command.
func TestACompileOverItsTimeRefusesThePlugin(t *testing.T) {
	t.Parallel()
	compile := &plugin.LimitError{What: plugin.LimitTime, Compiling: 30 * time.Second}
	if !coreapi.PluginRefused(fmt.Errorf("opening: %w", compile)) {
		t.Error("a compile over its time is not a refusal of the plugin")
	}
	if coreapi.PluginRefused(&plugin.LimitError{What: plugin.LimitTime}) {
		t.Error("a call over its time is a refusal of the plugin")
	}
}
