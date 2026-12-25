package porttest_test

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// pluginsPlants is, by label, a line the Plugins suite's failure must hold: a
// plant that fails for another reason is red and named (see passes).
func pluginsPlants() map[string]string {
	return map[string]string{
		"a list in the order installed":                "List = ",
		"an Open that fails beside another":            "of 8 at once = an Open beside another",
		"a root with none listed as an empty slice":    "want a nil list and no error",
		"an Open that ignores its ctx":                 "Open = <nil>, want an error matching context deadline exceeded",
		"an OpenFrom that reads other bundles":         "OpenFrom of bundles that cannot be read = ",
		"a call that ignores its ctx":                  "Plan = the plugin answered unsupported at /target: the standin serves source only, want an error matching context deadline exceeded",
		"a Close that frees nothing":                   "after Close answered no error",
		"a missing ref as a manifest refusal":          "want no plugin and ErrNotInstalled",
		"a digest refusal as a manifest one":           "Open = ",
		"a failed call answered as an empty answer":    "answered no error, want one",
		"a refusal that opened the plugin":             "Open of a refused plugin answered one",
		"a failure that matches every sentinel":        "matches a sentinel of the port besides what the failure names",
		"a refusal that ran the plugin's code":         "a refused plugin ran 1 calls of its code",
		"a fixture that counts no calls":               "the fixture counts no calls of the plugin's code",
		"a fixture with no pair that sorts two ways":   "want two versions of one name that sort one way as bytes",
		"a failure of one kind that is the others too": "want it taken as no other kind of failure",
		"a Judge that refuses nothing":                 "want ErrManifest",
		"a Judge that refuses everything":              "Judge of an opened plugin's manifest",
	}
}

// plantedPlugins wraps the stand-in's fixture, each plant breaking one promise.
type plantedPlugins struct {
	port.Plugins
	label string
	ran   *atomic.Int32
	// under counts the Opens under way; the first waits for came, sent by one
	// that found it under way
	under  *atomic.Int32
	waited *atomic.Bool
	came   chan struct{}
}

func (p plantedPlugins) List(ctx context.Context, root string) ([]model.PluginRef, error) {
	got, err := p.Plugins.List(ctx, root)
	switch {
	case p.label == "a list in the order installed" && len(got) > 1:
		got[0], got[len(got)-1] = got[len(got)-1], got[0]
	case p.label == "a root with none listed as an empty slice" && got == nil:
		got = []model.PluginRef{}
	case p.label == "a fixture with no pair that sorts two ways":
		got = slices.DeleteFunc(got, secondOfThePair)
	}
	return got, err
}

func (p plantedPlugins) OpenFrom(ctx context.Context, from port.Bundles, root string, ref model.PluginRef) (port.Plugin, error) {
	if p.label == "an OpenFrom that reads other bundles" {
		return p.Plugins.Open(ctx, root, ref)
	}
	return p.Plugins.OpenFrom(ctx, from, root, ref)
}

func (p plantedPlugins) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	if p.label == "an Open that ignores its ctx" {
		ctx = context.WithoutCancel(ctx)
	}
	if p.label == "an Open that fails beside another" {
		n := p.under.Add(1)
		defer p.under.Add(-1)
		if n > 1 {
			select {
			case p.came <- struct{}{}:
			default:
			}
			return nil, errors.New("an Open beside another")
		}
		// the first one stays under way until another comes, where the suite
		// opens at once; where it does not, the wait runs out
		if p.waited.CompareAndSwap(false, true) {
			select {
			case <-p.came:
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	got, err := p.Plugins.Open(ctx, root, ref)
	if p.label == "a refusal that ran the plugin's code" && err != nil {
		p.ran.Add(1)
	}
	switch {
	case p.label == "a missing ref as a manifest refusal" && err != nil && ref.Name == "absent":
		return nil, port.ErrManifest
	case p.label == "a digest refusal as a manifest one" && err != nil && errors.Is(err, port.ErrDigest):
		return nil, port.ErrManifest
	case p.label == "a refusal that opened the plugin" && err != nil:
		return &plantedPlugin{}, err
	case err != nil:
		return nil, err
	}
	return &plantedPlugin{Plugin: got, label: p.label}, nil
}

func (p plantedPlugins) Judge(m plugin.Tool) error {
	switch p.label {
	case "a Judge that refuses nothing":
		return nil
	case "a Judge that refuses everything":
		return port.ErrManifest
	}
	return p.Plugins.Judge(m)
}

// plantedPlugin is the opened plugin with its plant.
type plantedPlugin struct {
	port.Plugin
	label string
}

func (p *plantedPlugin) Close() error {
	if p.label == "a Close that frees nothing" || p.Plugin == nil {
		return nil
	}
	return p.Plugin.Close()
}

func (p *plantedPlugin) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	switch p.label {
	case "a call that ignores its ctx":
		ctx = context.WithoutCancel(ctx)
	}
	r, err := p.Plugin.Plan(ctx, in)
	if p.label == "a failure that matches every sentinel" && err != nil {
		err = errors.Join(err, port.ErrGrant, port.ErrStepNotReady, port.ErrTrap)
	}
	if p.label == "a failure of one kind that is the others too" && err != nil {
		err = errors.Join(err, &plugin.CallError{Code: plugin.CodeBug}, &plugin.LimitError{What: plugin.LimitTime}, &plugin.AnswerError{Why: "planted"})
	}
	if p.label == "a failed call answered as an empty answer" && err != nil {
		return plugin.PlanResponse{}, nil
	}
	return r, err
}

// secondOfThePair is the version of the stand-in's pair that sorts second as
// bytes.
func secondOfThePair(r model.PluginRef) bool { return r.Version == "1.0.2" }

// plantFixture is f with the plant of label: the adapter wrapped, or the
// fixture's own count taken out or made to see a run of code.
func plantFixture(f contracttest.PluginsFixture, label string) contracttest.PluginsFixture {
	ran := new(atomic.Int32)
	f.Plugins = plantedPlugins{
		Plugins: f.Plugins, label: label, ran: ran,
		under: new(atomic.Int32), waited: new(atomic.Bool), came: make(chan struct{}, 1),
	}
	switch label {
	case "a fixture with no pair that sorts two ways":
		f.Installed = slices.DeleteFunc(slices.Clone(f.Installed), secondOfThePair)
	case "a fixture that counts no calls":
		f.Ran = nil
	case "a refusal that ran the plugin's code":
		inner := f.Ran
		f.Ran = func(ref model.PluginRef) int { return inner(ref) + int(ran.Load()) }
	}
	return f
}

// TestAPluginsAdapterThatBreaksAPromiseFailsThePluginsSuite: the
// suite is red on a stand-in that lists in the order installed, lists none as an
// empty slice, ignores its ctx at Open or on a call, calls after Close, names a
// missing plugin as a manifest refusal, tells one refusal as another, answers a
// failed call with no error, or opens a plugin it refused. The control is the
// stand-in as it is.
func TestAPluginsAdapterThatBreaksAPromiseFailsThePluginsSuite(t *testing.T) {
	t.Parallel()
	for label, want := range pluginsPlants() {
		if passes(t, label, want, func(t *testing.T) {
			t.Helper()
			contracttest.Plugins(t, func(t *testing.T) contracttest.PluginsFixture {
				t.Helper()
				return plantFixture(standinFixture(t), label)
			})
		}) {
			t.Errorf("a plugins adapter with %s passed the suite", label)
		}
	}
	if !passes(t, control, "", func(t *testing.T) { t.Helper(); contracttest.Plugins(t, standinFixture) }) {
		t.Error("the control, the stand-in as it is, failed the suite")
	}
}
