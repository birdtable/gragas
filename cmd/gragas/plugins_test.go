package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostplugin "github.com/birdtable/gragas/internal/host/plugin"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// emptyModule is the smallest WebAssembly module: the magic and the version.
const emptyModule = "\x00asm\x01\x00\x00\x00"

// spinningModule is a command that imports nothing and whose _start loops
// forever and never yields: a type () -> (), one function of it, exported as
// _start, whose body is loop, br 0, end.
const spinningModule = emptyModule +
	"\x01\x04\x01\x60\x00\x00" +
	"\x03\x02\x01\x00" +
	"\x07\x0a\x01\x06_start\x00\x00" +
	"\x0a\x09\x01\x07\x00\x03\x40\x0c\x00\x0b\x0b"

// TestWorldsHostHoldsACallToTheProductsTimeLimit: the plugin host world
// makes leaves Config.TimeLimit at zero, so a call of it is held to the
// product's TimeLimit: an endless loop, run by the host's own Try, ends over
// the time limit before a caller that waits twice TimeLimit ends it. Risk:
// main handing the host a longer limit, which only a test may set, so a
// plugin that never ends holds a person's run for it. Planted red: world
// passing time.Hour ends the call on the caller's own deadline. No row reads
// the clock (arch.ports.1); the deadline is the measure.
func TestWorldsHostHoldsACallToTheProductsTimeLimit(t *testing.T) {
	t.Parallel()
	host := hostIn(t, testWorld(t, nil, config.Config{StateDir: testenv.TempDir(t)}).Plugins)
	t.Cleanup(func() { _ = host.Close(context.WithoutCancel(t.Context())) })
	tr, err := host.Try(t.Context(), plugin.Tool{}, []byte(spinningModule))
	if err != nil {
		t.Fatalf("Try of an endless loop = %v; want it compiled", err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 2*hostplugin.TimeLimit)
	defer cancel()
	_, err = tr.Raw(ctx, nil)
	if le, ok := errors.AsType[*plugin.LimitError](err); !ok || le.What != plugin.LimitTime {
		t.Errorf("a call of an endless loop on world's host = %v; want over the product's time limit of %s, before its caller's %s", err, hostplugin.TimeLimit, 2*hostplugin.TimeLimit)
	}
}

// standinManifest is a manifest of standin 1.0.0 for module that the engine's
// judgement passes.
func standinManifest(module []byte) []byte {
	return []byte(`{"contract": 4, "needs": ["off-entries"], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["plan", "entries"], "delivery": "none", "extends": false, "warning": false,
"programs": [{"id": "standin", "path": "bin/standin", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}],
"wasm": "` + porttest.Wasm(module) + `"}` + "\n")
}

// refusing is a Trust that approves nothing and counts its asks. The host
// only asks: any other method is a nil call, and panics.
type refusing struct {
	port.Trust
	asked atomic.Int64
}

func (r *refusing) Approved(context.Context, model.Digest) (bool, error) {
	r.asked.Add(1)
	return false, nil
}

// hostIn is the plugin host main's Plugins opens with, under what says a
// project's one approval.
func hostIn(t *testing.T, plugins port.Plugins) *hostplugin.Host {
	t.Helper()
	locked, ok := plugins.(coreapi.LockedPlugins)
	if !ok {
		t.Fatalf("main's Plugins is %T, want coreapi.LockedPlugins", plugins)
	}
	host, ok := locked.Plugins.(*hostplugin.Host)
	if !ok {
		t.Fatalf("main's Plugins opens with %T, want *plugin.Host", locked.Plugins)
	}
	return host
}

// TestMainsPluginsAreTheHostOverItsBundles: main fills
// Plugins with host/plugin's Host over host/fs's Bundles, so a root
// with no lock has no plugin, and an Open of one is port.ErrNotInstalled with
// no module run. Risk: a Plugins that is not the host, or a host that answers
// a plugin nobody locked. Planted: the same host over a Bundles that holds
// standin opens past ErrNotInstalled (below).
func TestMainsPluginsAreTheHostOverItsBundles(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	w := testWorld(t, nil, config.Config{StateDir: testenv.TempDir(t)})
	host := hostIn(t, w.Plugins)
	root := testenv.TempDir(t)
	// The List and the Open below leave the root, and the state folder, held
	// open by the tree, and a system may refuse to remove a folder that is
	// held. The cleanup runs before the TempDir's own, which was made first.
	t.Cleanup(func() { _ = host.Close(context.WithoutCancel(ctx)) })
	ref := model.PluginRef{Name: "standin", Version: "1.0.0"}
	if refs, err := w.Plugins.List(ctx, root); err != nil || len(refs) != 0 {
		t.Errorf("Plugins.List of a root with no lock = %v, %v; want none, nil", refs, err)
	}
	if _, err := w.Plugins.Open(ctx, root, ref); !errors.Is(err, port.ErrNotInstalled) {
		t.Errorf("Plugins.Open in a root with no lock = %v, want port.ErrNotInstalled", err)
	}
}

// TestAFreshMachineOpensAPluginOnlyOnceApproved: on a machine
// that never approved a plugin, so with no state folder at all, the host main
// makes over main's own approvals refuses standin.wasm as not approved, and
// for that alone: the missing record is no error of its own. Once main's
// Trust approves the lock's digest, the same host opens it. Risk: the first
// state of every machine read as a record that cannot be read, so the person
// is told of a missing file in place of the approval they owe. Planted:
// before the fix the refusal also matched fs.ErrNotExist, naming
// approvals.json.
func TestAFreshMachineOpensAPluginOnlyOnceApproved(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	wasm := configtest.StandinWasm(t)
	ref := model.PluginRef{Name: "standin", Version: "1.0.0"}
	bundles := &porttest.Bundles{}
	bundles.Put("/project", ref, standinManifest(wasm), wasm)
	state := filepath.Join(testenv.TempDir(t), "state") // not made: a fresh machine
	w := testWorld(t, nil, config.Config{StateDir: state})
	// The approval leaves the state folder held open, and a system may refuse
	// to remove one that is.
	host, ok := pluginsOf(w.FileNames, w.Trust, bundles, hostCalls{}).(*hostplugin.Host)
	if !ok {
		t.Fatal("pluginsOf makes no *plugin.Host")
	}
	t.Cleanup(func() { _ = host.Close(context.WithoutCancel(ctx)) })

	_, err := host.Open(ctx, "/project", ref)
	if !errors.Is(err, port.ErrNotApproved) || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Open before any approval = %v, want port.ErrNotApproved and no fs.ErrNotExist", err)
	}
	if _, err := os.Lstat(state); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open made the state folder %s: %v", state, err)
	}

	// The approve command's first approval: no prior yes, none
	// recorded for the name, and not the missing file.
	if _, err := w.Trust.Prior(ctx, "standin"); !errors.Is(err, fs.ErrNotExist) || strings.Contains(err.Error(), "approvals.json") {
		t.Fatalf("Prior on a fresh machine = %v, want fs.ErrNotExist, a first approval, and no word of the file", err)
	}
	b, err := bundles.Read(ctx, "/project", ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Trust.Approve(ctx, model.Approval{Digest: b.Locked, Ref: "standin@1.0.0", Grants: contracttest.DigestOf(1)}); err != nil {
		t.Fatalf("Approve on a fresh machine = %v", err)
	}
	p, err := host.Open(ctx, "/project", ref)
	if err != nil {
		t.Fatalf("Open once approved = %v", err)
	}
	if err := p.Close(); err != nil {
		t.Errorf("Close = %v", err)
	}
}

// TestMainsPluginHostAsksTheTrustItIsGiven: the host main makes
// judges a bundle with the engine's judgement and asks the Trust it is handed
// before it compiles anything, so a plugin nobody approved is
// port.ErrNotApproved. Risk: a host made with another Trust, or with none, so
// an approval made by gragas plugin approve is not the one the host reads.
// Planted: over bundles that hold none the Trust is never asked, so the
// count tells.
func TestMainsPluginHostAsksTheTrustItIsGiven(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	ref := model.PluginRef{Name: "standin", Version: "1.0.0"}
	bundles := &porttest.Bundles{}
	bundles.Put("/project", ref, standinManifest([]byte(emptyModule)), []byte(emptyModule))
	trust := &refusing{}
	names := testWorld(t, nil, config.Config{StateDir: testenv.TempDir(t)}).FileNames
	if _, err := pluginsOf(names, trust, bundles, hostCalls{}).Open(ctx, "/project", ref); !errors.Is(err, port.ErrNotApproved) {
		t.Errorf("Open of a plugin nobody approved = %v, want port.ErrNotApproved", err)
	}
	if n := trust.asked.Load(); n != 1 {
		t.Errorf("the Trust main handed the host was asked %d times, want 1", n)
	}

	t.Run("a host over no bundles never asks", func(t *testing.T) {
		t.Parallel()
		quiet := &refusing{}
		if _, err := pluginsOf(names, quiet, &porttest.Bundles{}, hostCalls{}).Open(ctx, "/project", ref); !errors.Is(err, port.ErrNotInstalled) {
			t.Errorf("Open over no bundles = %v, want port.ErrNotInstalled", err)
		}
		if n := quiet.asked.Load(); n != 0 {
			t.Errorf("the Trust was asked %d times over no bundles, want 0", n)
		}
	})
}

// TestPluginTestReportsTheOpenersRefusal: a bundle whose manifest names XDG_CACHE_HOME
// in cache_vars passes the schema and fails plugin test's C25 with the reason world's host, the opener,
// gives. The bundle holds no module, so none is loaded.
func TestPluginTestReportsTheOpenersRefusal(t *testing.T) {
	t.Parallel()
	host := hostIn(t, testWorld(t, nil, config.Config{StateDir: testenv.TempDir(t)}).Plugins)
	t.Cleanup(func() { _ = host.Close(context.WithoutCancel(t.Context())) })
	manifest := `{"contract": 4, "needs": ["cache-vars"], "kind": "tool", "name": "lint-a", "version": "2.0.0", "tool": "lint-a", "tool_versions": ">=10.13.0 <11.0.0", "targets": ["source"], "provides": ["entries"], "delivery": "none", "extends": false, "warning": false,
"programs": [{"id": "lint-a", "path": "bin/lint-a", "version_argv": ["--version"], "versions": ">=10.13.0 <11.0.0", "cache_vars": ["XDG_CACHE_HOME"]}],
"wasm": "` + porttest.Wasm([]byte(emptyModule)) + `"}` + "\n"
	w := porttest.NewWorld(t)
	w.Seed("plugins/lint-a/2.0.0", map[string]string{"plugin.json": manifest})
	ports := w.Ports()
	ports.Plugins = host
	got, err := coreapi.PluginTest(t.Context(), ports, "plugins/lint-a/2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = "XDG_CACHE_HOME is a variable the step's environment sets itself"
	for _, c := range got.Checks {
		if c.N != model.PluginOpenerCheck {
			continue
		}
		if c.Status != model.CheckFailed || !strings.Contains(strings.Join(c.What, "\n"), want) {
			t.Errorf("C25 = %s %v, want failed, saying %q", c.Status, c.What, want)
		}
		return
	}
	t.Error("plugin test holds no C25")
}
