package main

import (
	"errors"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestMainsPluginHostRefusesAToolNamedGragas: with main's judgement, a
// manifest whose tool is gragas is refused at open, before the approvals are
// asked, and one that spells it otherwise is refused by the schema's form. The
// trust approves nothing, so no module is loaded. Risk: the plugin's bindings
// are counted by nobody and its author is not told why.
func TestMainsPluginHostRefusesAToolNamedGragas(t *testing.T) {
	t.Parallel()
	ref := model.PluginRef{Name: "standin", Version: "1.0.0"}
	names := testWorld(t, nil, config.Config{StateDir: testenv.TempDir(t)}).FileNames
	for name, says := range map[string]string{"gragas": "gragas's own name", "Gragas": "/tool"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			manifest := strings.NewReplacer(`"tool": "standin"`, `"tool": "`+name+`"`, `{"id": "standin"`, `{"id": "`+name+`"`).Replace(string(standinManifest([]byte(emptyModule))))
			bundles := &porttest.Bundles{}
			bundles.Put("/project", ref, []byte(manifest), []byte(emptyModule))
			trust := &refusing{}
			_, err := pluginsOf(names, trust, bundles, hostCalls{}).Open(t.Context(), "/project", ref)
			if !errors.Is(err, port.ErrManifest) || !strings.Contains(err.Error(), says) {
				t.Fatalf("Open = %v; want ErrManifest that says %q", err, says)
			}
			if n := trust.asked.Load(); n != 0 {
				t.Errorf("Open asked the approvals %d times before it refused", n)
			}
		})
	}
}
