package coreapi

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestPluginsOpenedSideBySideStateTheFirstFailureAndCloseEveryOne: the
// plugins are opened at once, and what a run says is what it said when they
// were opened in turn.
func TestPluginsOpenedSideBySideStateTheFirstFailureAndCloseEveryOne(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		second error
		third  error
		want   error
	}{
		{"two fail, and the first in the list's order is stated", port.ErrDigest, port.ErrManifest, port.ErrDigest},
		{"the last alone fails", nil, port.ErrManifest, port.ErrManifest},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			host := &porttest.Standin{}
			var all []*porttest.StandinPlugin
			for i, failing := range []error{nil, c.second, c.third} {
				name := []string{"first", "second", "third"}[i]
				p := &porttest.StandinPlugin{Facts: plugin.Tool{Name: name, Version: "1.0.0", Tool: name}, OpenErr: failing}
				host.Install("/book", model.PluginRef{Name: name, Version: "1.0.0"}, p)
				all = append(all, p)
			}
			_, _, err := choosePlugins(t.Context(), host, "/book", nil)
			if !errors.Is(err, c.want) {
				t.Fatalf("choosePlugins = %v, want %v", err, c.want)
			}
			for i, p := range all {
				if opened, closed := p.Opened(); opened != closed {
					t.Errorf("plugin %d was opened %d times and closed %d", i, opened, closed)
				}
			}
		})
	}
}
