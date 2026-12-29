package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// judgedOpen opens what the stand-in lists only past the judge the host asks of
// a bundle, over the bundles put into it.
type judgedOpen struct {
	port.Plugins
	bundles *porttest.Bundles
}

func (j judgedOpen) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	b, err := j.bundles.Read(ctx, root, ref)
	if err != nil {
		return nil, err
	}
	if _, err := pluginbundle.Judge(ref, b); err != nil {
		return nil, err
	}
	return j.Plugins.Open(ctx, root, ref)
}

// Risk: a project has a plugin gragas does not take and check ends green, or
// does not say which plugin it is.
func TestCheckNamesAnInstalledPluginOfAnotherContract(t *testing.T) {
	t.Parallel()
	other := func(man string) []byte {
		return []byte(strings.Replace(man, `"contract": 4`, `"contract": 3`, 1))
	}
	plugins := map[string][]byte{
		"standin": other(`{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0"}`),
		"fixture": other(string(harnessManifest("fixture", "1.0.0"))),
	}
	books := map[string][]model.Rule{
		"with a rule bound":               goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")),
		"with no rule of a plugin's tool": goRules(rule("go.errors.1", "active", "task", "lint")),
	}
	for name, manifest := range plugins {
		for bound, book := range books {
			t.Run(name+" "+bound, func(t *testing.T) {
				t.Parallel()
				w, l := projectOf(t, book, map[string]string{"a.go": "package p\n"}, "go")
				servedBy(w.World, l.Root, name, "1.0.0", "golangci-lint")
				var b porttest.Bundles
				b.Put(string(l.Root), model.PluginRef{Name: name, Version: "1.0.0"}, manifest, listWasm())
				ports := w.Ports()
				a := asked()
				a.Plugins = coreapi.AuditPlugins{Plugins: judgedOpen{ports.Plugins, &b}, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
					Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer}
				got, err := checkIn(t, w, l, a)
				// with no rule of a plugin's tool only the row can name it
				if err != nil && bound == "with a rule bound" {
					namesBoth(t, name, err.Error())
					return
				}
				if err != nil {
					t.Fatalf("check failed: %v", err)
				}
				var said []string
				for _, n := range got.NotChecked {
					said = append(said, n.Msg)
				}
				namesBoth(t, name, strings.Join(said, "\n"))
				if got.Word() != model.NotReady {
					t.Errorf("check ended %q, want it not ready", got.Word())
				}
			})
		}
	}
}
