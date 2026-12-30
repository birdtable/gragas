package coreapi

import (
	"context"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/core/plugintest"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// triesTo is a host of plugins whose trial ends with err.
type triesTo struct {
	port.Plugins
	err error
}

func (h triesTo) Try(context.Context, plugin.Tool, []byte) (port.Trial, error) {
	return nil, h.err
}

// TestATrialsCompileOverItsTimeIsThePluginsRefusal: a module whose compile
// went past its deadline in a trial is why the host refused it, and no failure
// of the command; a call over its time stays one. Risk: a slow compile reads
// as a broken command.
func TestATrialsCompileOverItsTimeIsThePluginsRefusal(t *testing.T) {
	t.Parallel()
	compile := &plugin.LimitError{What: plugin.LimitTime, Compiling: 30 * time.Second}
	var b plugintest.Bundle
	_, err := tryModule(t.Context(), port.Ports{Plugins: triesTo{err: compile}}, &b)
	why := b.Refused
	if err != nil || why != compile.Error() {
		t.Errorf("tryModule = %q, %v; want the compile's words and no error", why, err)
	}
	b = plugintest.Bundle{}
	_, err = tryModule(t.Context(), port.Ports{Plugins: triesTo{err: &plugin.LimitError{What: plugin.LimitTime}}}, &b)
	why = b.Refused
	if err == nil || why != "" {
		t.Errorf("tryModule of a call over its time = %q, %v; want an error", why, err)
	}
}
