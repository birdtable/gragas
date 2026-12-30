package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestARuleThatSharesAKeyWithOneThatWaitsReachesTheBuild. Risk: two rules bind
// one key, one fills from a place the project has not named, and the other is
// left out of the placed file with it, or given to the plugin twice.
func TestARuleThatSharesAKeyWithOneThatWaitsReachesTheBuild(t *testing.T) {
	t.Parallel()
	bound := func(options map[string]any, fills any) []model.Binding {
		return []model.Binding{{Tool: "golangci-lint", Target: model.TargetType(plugin.TargetSource), Key: "depguard", Severity: model.SeverityError, Options: options, Fills: fills}}
	}
	plain := bound(map[string]any{"rules": map[string]any{"x": "error"}}, nil)
	waits := bound(map[string]any{"rules": map[string]any{"y": []any{nil}}}, map[string]any{"/rules/y/0": "views"})
	var at model.Root
	for name, order := range map[string][2]model.RuleID{
		"the rule with no place first": {"go.a.1", "go.b.1"},
		"the rule with a place first":  {"go.b.1", "go.a.1"},
	} {
		with, without := order[1], order[0]
		other := bound(map[string]any{"deny": []any{nil}}, map[string]any{"/deny/0": "other"})
		other[0].Key = "c"
		book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}, {ID: "other", Shape: "paths"}}}, Rules: []model.Rule{
			{ID: without, Status: model.Active, Bindings: plain}, {ID: with, Status: model.Active, Bindings: waits},
			{ID: "go.c.1", Status: model.Active, Bindings: other},
		}}
		bs := []audit.Binding{{Rule: "go.a.1", Tool: "golangci-lint", Key: "depguard"}, {Rule: "go.b.1", Tool: "golangci-lint", Key: "depguard"}, {Rule: "go.c.1", Tool: "golangci-lint", Key: "c"}}
		for _, named := range []bool{false, true} {
			pinned, want, deny := map[string]any{"other": []any{"api/**"}}, []model.RuleID{without}, "map[x:error]"
			if named {
				pinned["views"], want = []any{"web/**"}, []model.RuleID{"go.a.1", "go.b.1"}
				deny = "map[x:error y:[web/**]]"
			}
			built, err := completedEntries(context.Background(), depguardAdds{}, at, book, pinned, plugin.Tool{Tool: "golangci-lint", Targets: []plugin.Target{plugin.TargetSource}})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range built {
				opt := e.Binding.Options["rules"]
				if e.Binding.Key == "c" {
					opt = e.Binding.Options["deny"]
				}
				got = append(got, fmt.Sprint(e.Binding.Key, e.Rules, opt))
			}
			slices.Sort(got)
			both := []string{"c[go.c.1] [api/**]", fmt.Sprint("depguard", want, " ", deny)}
			if !slices.Equal(got, both) {
				t.Errorf("%s, named %v: the build is given %v; want %v", name, named, got, both)
			}

			f, err := newPlaceFill(book, pinned)
			if err != nil {
				t.Fatal(err)
			}
			if f.book, f.chain, err = presetChain(context.Background(), port.Ports{Plugins: depguardAdds{}}, at, book); err != nil {
				t.Fatal(err)
			}
			var asked []plugin.BuildEntry
			unlisted := map[string]string{}
			f.complete(context.Background(), nil, release.Fetched{}, buildKept{asked: &asked, as: "golangci-lint"}, bs,
				releaseSide{map[string][]byte{"golangci-lint.json": []byte("{}\n")}, unlisted, nil})
			got = nil
			for _, e := range asked {
				got = append(got, fmt.Sprint(e.Key, e.Rules))
			}
			slices.Sort(got)
			rebuilt := []string{"c[go.c.1]", fmt.Sprint("depguard", want)}
			if !slices.Equal(got, rebuilt) || len(unlisted) != 0 {
				t.Errorf("%s, named %v: check asks for %v, leaves %v; want %v", name, named, got, unlisted, rebuilt)
			}
		}
	}
}

// TestAChangedGroupOfAWholeSetChangesWhatIsBuilt: the build is given the whole
// set as the pin names it, so a placed file made before a group changed differs
// from the build.
//
// Risk: a project drops a layer and the placed file still passes.
func TestAChangedGroupOfAWholeSetChangesWhatIsBuilt(t *testing.T) {
	t.Parallel()
	book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "layers", Shape: "sets"}}}, Rules: []model.Rule{
		{ID: "go.a.1", Status: model.Active, Bindings: []model.Binding{{Tool: "golangci-lint", Target: model.TargetType(plugin.TargetSource), Key: "depguard",
			Severity: model.SeverityError, Options: map[string]any{"layers": nil}, Fills: map[string]any{"/layers": "layers"}}}},
	}}
	// the example's groups are the ones the set has
	book.Vocabulary.Places[0].Example = `{"core":["c/**"],"domain":["d/**"]}`
	core, domain := []any{"core/**"}, []any{"model/**"}
	for name, c := range map[string]struct {
		groups map[string]any
		want   string
	}{
		"both":      {map[string]any{"core": core, "domain": domain}, "map[core:[core/**] domain:[model/**]]"},
		"one added": {map[string]any{"core": core}, "map[core:[core/**]]"},
		"changed":   {map[string]any{"core": []any{"lib/**"}, "domain": domain}, "map[core:[lib/**] domain:[model/**]]"},
	} {
		built, err := completedEntries(context.Background(), depguardAdds{}, "", book, map[string]any{"layers": c.groups},
			plugin.Tool{Tool: "golangci-lint", Targets: []plugin.Target{plugin.TargetSource}})
		if err != nil || len(built) != 1 || fmt.Sprint(built[0].Binding.Options["layers"]) != c.want {
			t.Errorf("%s: the build is given %+v, %v; want %s", name, built, err, c.want)
		}
	}
}

// Two rules with no place share a key, each with a member of its own; a third
// rule, of another key, has its place named. check's release side has to hold
// what the project's build holds.
func TestCheckRebuildsASharedKeyWithTheOptionsABuildIsGiven(t *testing.T) {
	t.Parallel()
	bound := func(key string, at plugin.Target, options map[string]any, fills any) []model.Binding {
		return []model.Binding{{Tool: "golangci-lint", Target: model.TargetType(at), Key: key, Severity: model.SeverityError, Options: options, Fills: fills}}
	}
	x, y := map[string]any{"rules": map[string]any{"x": "error"}}, map[string]any{"rules": map[string]any{"y": "error"}}
	second := plugin.Target("package")
	pick := func(rules ...string) (bs []audit.Binding) {
		for _, r := range rules {
			key := "depguard"
			if r == "go.c.1" {
				key = "c"
			}
			bs = append(bs, audit.Binding{Rule: r, Tool: "golangci-lint", Key: key})
		}
		return bs
	}
	for name, c := range map[string]struct {
		at plugin.Target
		bs []audit.Binding
	}{
		"one target":                          {plugin.TargetSource, pick("go.a.1", "go.b.1", "go.c.1")},
		"two targets":                         {second, pick("go.a.1", "go.b.1", "go.c.1")},
		"the second rule is not picked by bs": {plugin.TargetSource, pick("go.a.1", "go.c.1")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "other", Shape: "paths"}}}, Rules: []model.Rule{
				{ID: "go.a.1", Status: model.Active, Bindings: bound("depguard", plugin.TargetSource, x, nil)},
				{ID: "go.b.1", Status: model.Active, Bindings: bound("depguard", c.at, y, nil)},
				{ID: "go.c.1", Status: model.Active, Bindings: bound("c", plugin.TargetSource, map[string]any{"deny": []any{nil}}, map[string]any{"/deny/0": "other"})},
			}}
			pinned := map[string]any{"other": []any{"api/**"}}
			var at model.Root
			built, err := completedEntries(context.Background(), depguardAdds{}, at, book, pinned, plugin.Tool{Tool: "golangci-lint", Targets: []plugin.Target{plugin.TargetSource, second}})
			if err != nil {
				t.Fatal(err)
			}
			var project, checked []string
			for _, e := range built {
				project = append(project, fmt.Sprint(e.Binding.Key, " ", e.Binding.Target, " ", e.Rules, " ", e.Binding.Options))
			}
			f, err := newPlaceFill(book, pinned)
			if err != nil {
				t.Fatal(err)
			}
			if f.book, f.chain, err = presetChain(context.Background(), port.Ports{Plugins: depguardAdds{}}, at, book); err != nil {
				t.Fatal(err)
			}
			entries, _ := f.entries(f.chain, func(rule model.RuleID, bd model.Binding) bool { return standsFor(rule, bd, "golangci-lint", c.bs) })
			var asked []plugin.BuildEntry
			unlisted := map[string]string{}
			f.complete(context.Background(), nil, release.Fetched{}, keptAtBoth{buildKept{asked: &asked, as: "golangci-lint"}}, c.bs, releaseSide{map[string][]byte{"golangci-lint.json": []byte("{}\n")}, unlisted, nil})
			for _, e := range asked {
				checked = append(checked, fmt.Sprint(e.Key, " ", e.Target, " ", e.Rules, " ", e.Options))
			}
			slices.Sort(project)
			slices.Sort(checked)
			t.Logf("entries picked %d, unlisted %v", len(entries), unlisted)
			if fmt.Sprint(project) != fmt.Sprint(checked) {
				t.Errorf("\nproject's build %q\ncheck's release side %q", project, checked)
			}
		})
	}
}

// Risk: check says a right project differs: a rule that applies has no place,
// and one outside scope that shares its key has its place named, so the
// project's build joins both while check keeps the release's file, with one.
func TestCheckRebuildsAKeyARuleOutsideScopeCompletes(t *testing.T) {
	t.Parallel()
	bound := func(options map[string]any, fills any) []model.Binding {
		return []model.Binding{{Tool: "golangci-lint", Target: model.TargetType(plugin.TargetSource), Key: "depguard", Severity: model.SeverityError, Options: options, Fills: fills}}
	}
	book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "other", Shape: "paths"}}}, Rules: []model.Rule{
		{ID: "go.a.1", Status: model.Active, Bindings: bound(map[string]any{"rules": map[string]any{"x": "error"}}, nil)},
		{ID: "go.b.1", Status: model.Active, Bindings: bound(map[string]any{"rules": map[string]any{"y": []any{nil}}}, map[string]any{"/rules/y/0": "other"})},
	}}
	pinned := map[string]any{"other": []any{"api/**"}}
	var at model.Root
	built, err := completedEntries(context.Background(), depguardAdds{}, at, book, pinned, plugin.Tool{Tool: "golangci-lint", Targets: []plugin.Target{plugin.TargetSource}})
	if err != nil {
		t.Fatal(err)
	}
	var project, checked []string
	for _, e := range built {
		project = append(project, fmt.Sprint(e.Binding.Key, " ", e.Rules, " ", e.Binding.Options))
	}
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		t.Fatal(err)
	}
	if f.book, f.chain, err = presetChain(context.Background(), port.Ports{Plugins: depguardAdds{}}, at, book); err != nil {
		t.Fatal(err)
	}
	var asked []plugin.BuildEntry
	unlisted := map[string]string{}
	bs := []audit.Binding{{Rule: "go.a.1", Tool: "golangci-lint", Key: "depguard"}}
	f.complete(context.Background(), nil, release.Fetched{}, buildKept{asked: &asked, as: "golangci-lint"}, bs, releaseSide{map[string][]byte{"golangci-lint.json": []byte("{}\n")}, unlisted, nil})
	for _, e := range asked {
		checked = append(checked, fmt.Sprint(e.Key, " ", e.Rules, " ", e.Options))
	}
	if len(project) != 1 || fmt.Sprint(project) != fmt.Sprint(checked) || len(unlisted) != 0 {
		t.Errorf("\nproject's build %q\ncheck's release side %q, leaves %v", project, checked, unlisted)
	}
}

// Risk: the places of the whole book cannot be filled over a rule that does not
// apply here, and check compares the release's file, which the project's build
// would not make.
func TestCheckLeavesAPresetARuleOutsideScopeCannotComplete(t *testing.T) {
	t.Parallel()
	bound := func(value, fills any) []model.Binding {
		return []model.Binding{{Tool: "golangci-lint", Target: model.TargetType(plugin.TargetSource), Key: "depguard", Severity: model.SeverityError, Options: map[string]any{"rules": value}, Fills: fills}}
	}
	book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "other", Shape: "paths"}}}, Rules: []model.Rule{
		{ID: "go.a.1", Status: model.Active, Bindings: bound(map[string]any{"x": "error"}, nil)},
		{ID: "go.b.1", Status: model.Active, Bindings: bound(map[string]any{"y": []any{nil}}, map[string]any{"/rules/y/0": "other"})},
	}}
	f, err := newPlaceFill(book, map[string]any{"other": []any{"api/**"}})
	if err != nil {
		t.Fatal(err)
	}
	var at model.Root
	if f.book, f.chain, err = presetChain(context.Background(), port.Ports{Plugins: depguardAdds{}}, at, book); err != nil {
		t.Fatal(err)
	}
	var asked []plugin.BuildEntry
	presets, unlisted := map[string][]byte{"golangci-lint.json": []byte("{}\n")}, map[string]string{}
	f.complete(context.Background(), nil, release.Fetched{}, buildFails{buildKept{asked: &asked, as: "golangci-lint"}}, []audit.Binding{{Rule: "go.a.1", Tool: "golangci-lint", Key: "depguard"}}, releaseSide{presets, unlisted, nil})
	if len(presets) != 0 || !strings.Contains(unlisted["golangci-lint.json"], "could not be completed with the project's places") {
		t.Errorf("presets %q, leaves %v", presets, unlisted)
	}
}

// buildFails is buildKept whose build fails.
type buildFails struct{ buildKept }

func (buildFails) Build(context.Context, plugin.BuildRequest) (plugin.BuildResponse, error) {
	return plugin.BuildResponse{}, errors.New("no file for these entries")
}

// keptAtBoth is buildKept serving the second target too.
type keptAtBoth struct{ buildKept }

func (k keptAtBoth) Manifest() plugin.Tool {
	m := k.buildKept.Manifest()
	m.Targets = []plugin.Target{plugin.TargetSource, "package"}
	return m
}

// depguardAdds is an install of the one plugin that says, as golangci-lint's
// does, that a member of depguard's rules only adds.
type depguardAdds struct{ port.Plugins }

func (depguardAdds) List(context.Context, string) ([]model.PluginRef, error) {
	return []model.PluginRef{{Name: "golangci-lint", Version: "1.0.0"}}, nil
}

func (depguardAdds) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return depguardAdder{}, nil
}

type depguardAdder struct{ port.Plugin }

func (depguardAdder) Manifest() plugin.Tool {
	return plugin.Tool{Name: "golangci-lint", Version: "1.0.0", Tool: "golangci-lint", MembersAdd: []plugin.MembersAdd{{Key: "depguard", Options: []string{"rules"}}}}
}

func (depguardAdder) Close() error { return nil }

// TestThePresetOfAnIndexIsToldItsMembersAdd: the index keeps no plugin's word,
// so the preset it gives is told it before its options are joined.
func TestThePresetOfAnIndexIsToldItsMembersAdd(t *testing.T) {
	t.Parallel()
	of := func(name string) model.PresetEntry {
		return model.PresetEntry{Binding: model.Binding{Tool: "golangci-lint", Key: "depguard", Severity: model.SeverityError, Options: map[string]any{"rules": map[string]any{name: true}}}}
	}
	preset := []model.PresetEntry{of("a"), of("b")}
	toldEntries(context.Background(), depguardAdds{}, "/proj", preset)
	for _, e := range preset {
		if !slices.Equal(e.Binding.MembersAdd, []string{"rules"}) {
			t.Errorf("told %v", e.Binding.MembersAdd)
		}
	}
}

// completedEntries is the entries of m's tool a project's build is given: taken
// from the book as a release takes its own, at m's targets alone, and left as
// link.Released leaves them with the places pinned names.
func completedEntries(ctx context.Context, installed port.Plugins, at model.Root, book model.Book, pinned map[string]any, m plugin.Tool) ([]link.Entry, error) {
	left, _, err := completedWith(ctx, installed, at, projectBooked{book: book, pinned: pinned}, m)
	return left, err
}
