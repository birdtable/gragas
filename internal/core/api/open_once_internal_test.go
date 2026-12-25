package coreapi

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

type countedPlugins struct {
	port.Plugins
	opens *atomic.Int32
	err   error
}

func (p countedPlugins) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	p.opens.Add(1)
	if p.err != nil {
		return nil, p.err
	}
	return countedPlugin{}, nil
}

func TestAPluginIsOpenedOnce(t *testing.T) {
	t.Parallel()
	var opens atomic.Int32
	o := OpenOnce(countedPlugins{opens: &opens})
	var wg sync.WaitGroup
	for range 8 {
		for _, name := range []string{"a", "b"} {
			wg.Go(func() {
				p, err := o.Open(t.Context(), "root", model.PluginRef{Name: name, Version: "1"})
				if err != nil || p.Close() != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	if n := opens.Load(); n != 2 {
		t.Fatalf("%d opens of 2 plugins", n)
	}
}

func TestARefusedOpenIsAskedAgain(t *testing.T) {
	t.Parallel()
	var opens atomic.Int32
	o := OpenOnce(countedPlugins{opens: &opens, err: errors.New("not approved")})
	for range 2 {
		if _, err := o.Open(t.Context(), "root", model.PluginRef{Name: "a"}); err == nil {
			t.Fatal("no error")
		}
	}
	if n := opens.Load(); n != 2 {
		t.Fatalf("%d opens, want 2", n)
	}
}
