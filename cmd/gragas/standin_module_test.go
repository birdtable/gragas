package main

import (
	"context"
	"testing"
	"time"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	hostplugin "github.com/birdtable/gragas/internal/host/plugin"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// approving is a Trust that approves every digest. The host only asks: any
// other method is a nil call, and panics.
type approving struct{ port.Trust }

func (approving) Approved(context.Context, model.Digest) (bool, error) { return true, nil }

// standinCallLimit is the time limit of one call of the cases' host: two
// minutes, past any call measured on a loaded machine under the race
// detector, and well inside go test's own timeout.
const standinCallLimit = 2 * time.Minute

// TestTheHostServesStandinWasmAsTheCasesSay:
// standin.wasm, built from internal/dev/standin, opened by the host main
// makes, with the engine's codec and judgement, answers every case of
// internal/port/contracttest as the in-memory fake and the source called in
// process do, and every request of the trial suite, sent as bytes, as the fake
// does. Risk: the module answers otherwise than the fake every core test
// uses, or the host reads its answer otherwise than the codec, so a core test
// that passes on the fake fails, or passes wrongly, on the real plugin.
//
// The host is main's, by pluginsOf, with standinCallLimit in place of the
// product's TimeLimit. A call's time is the wall clock's, and a standin call
// is CPU work: about 30 ms alone, 0.44 s under the race detector, and 2 to
// 5 s with eight at once on two cores, so on a hosted runner, where go test
// runs the packages at once, a limit of 5 s ended calls of the cases that
// would have answered. The cases test the answers, not
// the limit, which TestC24AnEndlessLoopEndsWithinTheTimeLimit holds. A row
// with no t.Parallel runs before the package's parallel ones resume, so its
// calls run beside no other test of the package.
//
//nolint:paralleltest // serial: its calls run beside no other test of the package; the limit is standinCallLimit's
func TestTheHostServesStandinWasmAsTheCasesSay(t *testing.T) {
	wasm := configtest.StandinWasm(t)
	ref := model.PluginRef{Name: "standin", Version: "1.0.0"}
	bundles := &porttest.Bundles{}
	bundles.Put("/project", ref, standinManifest(wasm), wasm)
	names := testWorld(t, nil, config.Config{StateDir: testenv.TempDir(t)}).FileNames
	host, ok := pluginsOf(names, approving{}, bundles, hostCalls{limit: standinCallLimit}).(*hostplugin.Host)
	if !ok {
		t.Fatal("pluginsOf makes no *plugin.Host")
	}
	t.Cleanup(func() { _ = host.Close(context.WithoutCancel(t.Context())) })
	contracttest.Plugin(t, func(t *testing.T) port.Plugin {
		t.Helper()
		p, err := host.Open(t.Context(), "/project", ref)
		if err != nil {
			t.Fatalf("Open of standin.wasm = %v", err)
		}
		t.Cleanup(func() { _ = p.Close() })
		return p
	})
	contracttest.Trial(t, func(t *testing.T) port.Trial {
		t.Helper()
		p, err := host.Try(t.Context(), plugin.Tool{Name: "standin"}, wasm)
		if err != nil {
			t.Fatalf("Try of standin.wasm = %v", err)
		}
		t.Cleanup(func() { _ = p.Close() })
		return p
	})
}
