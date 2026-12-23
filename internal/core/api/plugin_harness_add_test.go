package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// harnessAsk adds the fixture harness named standin of version.
func harnessAsk(root model.Root, run, version string) coreapi.PluginAddAsk {
	a := addAsk(root, run)
	a.Ref.Version = version
	a.Files = []model.File{{Path: "plugin.wasm", Data: listWasm()}, {Path: "manifest.json", Data: harnessManifest("standin", version)}}
	return a
}

// TestPluginAddReadsTheKindTheLockHoldsUnderAName: through the lock and the
// folder on disk, a tool is not followed by a harness of its name, nor the
// other way round, at any version.
func TestPluginAddReadsTheKindTheLockHoldsUnderAName(t *testing.T) {
	t.Parallel()
	for held, pair := range map[string][2]func(model.Root) coreapi.PluginAddAsk{
		"tool": {
			func(r model.Root) coreapi.PluginAddAsk { return addAsk(r, "run-1") },
			func(r model.Root) coreapi.PluginAddAsk { return harnessAsk(r, "run-2", "2.0.0") },
		},
		"harness": {
			func(r model.Root) coreapi.PluginAddAsk { return harnessAsk(r, "run-1", "2.0.0") },
			func(r model.Root) coreapi.PluginAddAsk { return addAsk(r, "run-2") },
		},
	} {
		t.Run(held+" held", func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
			root := w.Seed("repo", map[string]string{"keep": "k"})
			ctx := context.Background()
			c, ref, err := coreapi.PluginAdd(ctx, w.Ports(), pair[0](root))
			if err != nil || ref != nil {
				t.Fatal(ref, err)
			}
			if out := c.Apply(ctx, ""); out.Word != model.Done {
				t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
			}
			_, _, err = coreapi.PluginAdd(ctx, w.Ports(), pair[1](root))
			if !errors.Is(err, plugins.ErrOtherKind) || !strings.Contains(err.Error(), "as a "+held+" plugin") {
				t.Errorf("PluginAdd of the other kind = %v, want ErrOtherKind naming %s", err, held)
			}
		})
	}
}

// TestPluginAddOverAVersionWhoseKindCannotBeReadIsRefused: every locked
// version of the name is read, and one that does not read is no "none".
// Risk: a harness is added over a locked tool whose manifest is damaged.
func TestPluginAddOverAVersionWhoseKindCannotBeReadIsRefused(t *testing.T) {
	t.Parallel()
	entry := func(v string) pluginbundle.LockEntry {
		return pluginbundle.LockEntry{Ref: model.PluginRef{Name: "standin", Version: v}, Source: "file:standin",
			Digest: model.Digest(digest.Prefixed([]byte(v)))}
	}
	folder := func(v string) string {
		return pluginbundle.FolderOf(entry(v).Ref) + "/" + pluginbundle.ManifestFile
	}
	lock := string(pluginbundle.EncodePluginLock([]pluginbundle.LockEntry{entry("1.0.0"), entry("1.5.0")}))
	for name, c := range map[string]struct {
		second string
		want   string
	}{
		"the second does not read": {"not json", "standin 1.5.0"},
		"the second is a harness":  {string(harnessManifest("standin", "1.5.0")), "both"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("repo", map[string]string{
				pluginbundle.PluginLockPath: lock,
				folder("1.0.0"):             string(listManifest("standin", "1.0.0")),
				folder("1.5.0"):             c.second,
			})
			_, _, err := coreapi.PluginAdd(context.Background(), w.Ports(), harnessAsk(root, "run-1", "2.0.0"))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("PluginAdd = %v, want a refusal saying %q", err, c.want)
			}
		})
	}
}
