package plugin

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAModuleThatDoesNotCompileAtItsFirstCallSaysSo: the error of a first call
// over a module that is refused names the plugin and its version and matches
// port.ErrNotCompiled and port.ErrModule. A context that ended is its own
// error. The module is never a plugin's: nothing is installed or approved.
func TestAModuleThatDoesNotCompileAtItsFirstCallSaysSo(t *testing.T) {
	t.Parallel()
	h, err := New(Config{Bundles: &porttest.Bundles{}, Trust: &approvals{}, Judge: func(plugin.Tool) error { return nil }, Codec: &codec{}, Features: []string{}, Reserved: reservedOfTheRows()})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := h.Close(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	of := func() *opened {
		return &opened{host: h, opened: context.Background(), manifest: plugin.Tool{Name: "demo-plugin", Version: "1.1.1"}, wasm: []byte("no module")}
	}
	err = of().ready(context.Background())
	if !errors.Is(err, port.ErrNotCompiled) || !errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), "demo-plugin 1.1.1") {
		t.Errorf("ready = %v; want port.ErrNotCompiled and port.ErrModule, naming the plugin", err)
	}
	ended, end := context.WithCancel(context.Background())
	end()
	if err := of().ready(ended); !errors.Is(err, context.Canceled) || errors.Is(err, port.ErrNotCompiled) {
		t.Errorf("ready over an ended context = %v; want the context's own error", err)
	}
}
