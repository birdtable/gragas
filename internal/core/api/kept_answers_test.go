package coreapi_test

import (
	"context"
	"fmt"
	"path"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/wire"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// keeping is the stand-in's plugins as the host's are: each opened one is a
// port.Keeper, which reads a kept answer with the engine's codec and keeps the
// answer of a live call. It records what was asked of a module.
type asking struct {
	port.Plugins
	codec *wire.Codec
	// live counts the calls that reached a module, by operation.
	live map[plugin.Op]int
	// current is the store the next command opens its plugins with.
	current port.Answers
	// ask is what the check is asked with, for a test to change between two.
	ask *coreapi.ProjectAsk
	// asked is the requests of each operation, to plant an answer under.
	asked map[plugin.Op][]askedOf
}

type askedOf struct {
	manifest plugin.Tool
	request  []byte
	scratch  string
}

func (k *asking) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	p, err := k.Plugins.Open(ctx, root, ref)
	return keeperOf{p, k}, err
}

func (k *asking) OpenFrom(ctx context.Context, from port.Bundles, root string, ref model.PluginRef) (port.Plugin, error) {
	p, err := k.Plugins.OpenFrom(ctx, from, root, ref)
	return keeperOf{p, k}, err
}

type keeperOf struct {
	port.Plugin
	of *asking
}

func (p keeperOf) Keeping(a port.Answers) port.Keeper { return answering{p, a} }

type answering struct {
	keeperOf
	answers port.Answers
}

func through[A any, P interface {
	*A
	ToCanon() canon.Value
}](p answering, op plugin.Op, body canon.Value, scratch *string, decode func([]byte) (A, error), call func() (A, error)) (A, error) {
	var none A
	req, err := p.of.codec.EncodeRequest(wire.NewRequest(op, body.(canon.Object)))
	if err != nil {
		return none, err
	}
	folder := ""
	if scratch != nil {
		folder = *scratch
	}
	p.of.asked[op] = append(p.of.asked[op], askedOf{p.Manifest(), req, folder})
	if out, ok := p.answers.Kept(p.Manifest(), req, folder); ok {
		return decode(out)
	}
	p.of.live[op]++
	got, err := call()
	if err != nil {
		return got, err
	}
	out, err := canon.Encode(canon.Object{"ok": P(&got).ToCanon()}, canon.Canonical)
	if err != nil {
		return none, err
	}
	p.answers.Keep(p.Manifest(), req, folder, out)
	return got, nil
}

func (p answering) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	var grants []string
	for _, prog := range p.Manifest().Programs {
		switch {
		case prog.Found != nil:
			grants = append(grants, prog.Found.ID)
		case prog.At != nil:
			grants = append(grants, prog.At.ID)
		case prog.Script != nil:
			grants = append(grants, prog.Script.ID)
		}
	}
	return through(p, plugin.OpPlan, in.ToCanon(), in.Scratch, func(out []byte) (plugin.PlanResponse, error) {
		return p.of.codec.DecodePlan(out, in.Round, grants)
	}, func() (plugin.PlanResponse, error) { return p.Plugin.Plan(ctx, in) })
}

func (p answering) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return through(p, plugin.OpEntries, in.ToCanon(), in.Scratch, p.of.codec.DecodeEntries,
		func() (plugin.EntriesResponse, error) { return p.Plugin.Entries(ctx, in) })
}

func (p answering) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	mark := ""
	if in.Mark != nil {
		mark = *in.Mark
	}
	return through(p, plugin.OpBuild, in.ToCanon(), nil, func(out []byte) (plugin.BuildResponse, error) {
		return p.of.codec.DecodeBuild(out, mark)
	}, func() (plugin.BuildResponse, error) { return p.Plugin.Build(ctx, in) })
}

// writtenOwned reads a file the check wrote below home from the tree, as a
// disk would: the stand-in world keeps the two apart.
type writtenOwned struct {
	port.Owned
	tree port.Tree
	home model.Root
}

func (o writtenOwned) ReadOwned(at string) ([]byte, error) {
	if rel, below := strings.CutPrefix(at, string(o.home)+"/"); below {
		return o.tree.Read(o.home, rel)
	}
	return o.Owned.ReadOwned(at)
}

// keptCheck is a check of a placed project that keeps its plugins' answers for
// a gragas of build, and then whatever then does with the check made again.
func keptCheck(t *testing.T, build string, then func(k *asking, a port.Answers, first model.ProjectCheck, again func() (model.ProjectCheck, error), written func() int)) {
	t.Helper()
	k := &asking{live: map[plugin.Op]int{}, asked: map[plugin.Op][]askedOf{}}
	var store port.Answers
	// a tool whose config is read before its entries: plan, entries and build
	files := map[string]string{"package.json": "{}"}
	c := placedProject{
		own:     "d on\n",
		files:   files,
		install: readsProjectFile("package.json", `"knip"`, files),
		bundle:  boundStandin(t),
		wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
			readsScratch(p, a)
			k.Plugins, k.codec = a.Plugins.Plugins, wire.New(p.FileNames)
			store = coreapi.NewKeptAnswers(build)
			a.Answers, k.ask, k.current = store, a, store
			a.Plugins.Plugins = coreapi.OpenOnce(coreapi.KeepingPlugins(k, store))
			home, tree := model.Root("/kept"), p.Tree
			p.Owned = writtenOwned{p.Owned, tree, home}
			a.Kept = coreapi.Kept{Parent: "/kept", Name: "cache", Version: "1.0.0", Rel: func(kind, d string) string { return kind + "/" + d },
				Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
		},
		after: func(_ *porttest.World, home model.Root, p port.Ports, first model.ProjectCheck, check func() (model.ProjectCheck, error)) {
			written := func() int {
				entries, err := p.Tree.List(home, "cache/answers", model.Every)
				if err != nil {
					return 0
				}
				n := 0
				for _, e := range entries {
					if !e.Dir {
						n++
					}
				}
				return n
			}
			then(k, store, first, func() (model.ProjectCheck, error) {
				clear(k.live)
				// a later run is another command, which remembers no answer
				k.ask.Plugins.Plugins = coreapi.OpenOnce(coreapi.KeepingPlugins(k, k.current))
				return check()
			}, written)
		},
	}
	if _, _, err := c.check(t); err != nil {
		t.Fatal(err)
	}
}

// TestASecondCheckAsksNoModuleAndSaysTheSame: the second check of a project
// that did not change calls no module for plan, entries, build or compare, and its
// findings and rows are the first one's, in their order.
func TestASecondCheckAsksNoModuleAndSaysTheSame(t *testing.T) {
	t.Parallel()
	keptCheck(t, "build one", func(k *asking, _ port.Answers, first model.ProjectCheck, again func() (model.ProjectCheck, error), written func() int) {
		if k.live[plugin.OpPlan] == 0 || k.live[plugin.OpEntries] == 0 || k.live[plugin.OpBuild] == 0 || written() == 0 {
			t.Fatalf("the control: the first check asked %v and kept %d", k.live, written())
		}
		got, err := again()
		if err != nil {
			t.Fatal(err)
		}
		if len(k.live) != 0 {
			t.Errorf("the second check asked the modules: %v", k.live)
		}
		if !reflect.DeepEqual(got.Findings, first.Findings) || !reflect.DeepEqual(got.NotChecked, first.NotChecked) {
			t.Errorf("the second check says\n%+v\n%+v\nthe first\n%+v\n%+v", got.Findings, got.NotChecked, first.Findings, first.NotChecked)
		}
	})
}

// plant keeps, as the engine's own write does and so with a seal that fits, an
// answer under each request op was asked with.
func plant(t *testing.T, k *asking, store port.Answers, op plugin.Op, ok canon.Value) {
	t.Helper()
	if len(k.asked[op]) == 0 {
		t.Fatalf("the check asked no %s: %v", op, k.live)
	}
	out, err := canon.Encode(canon.Object{"ok": ok}, canon.Canonical)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range k.asked[op] {
		store.Keep(q.manifest, q.request, q.scratch, out)
	}
}

// TestAKeptBuildTheManifestRefusesIsRefused: a kept build answer is held to the
// manifest as a live one is (plugins.JudgeBuild), whatever seal it has.
func TestAKeptBuildTheManifestRefusesIsRefused(t *testing.T) {
	t.Parallel()
	keptCheck(t, "build one", func(k *asking, store port.Answers, _ model.ProjectCheck, again func() (model.ProjectCheck, error), _ func() int) {
		plant(t, k, store, plugin.OpBuild, plugin.BuildResponse{
			Files: builtConf("a on\n").Files, Lines: []plugin.AddLine{}, NotDone: []plugin.NotDone{},
			Requires: []plugin.Requirement{{Name: "example.com/never-listed", Rules: []string{"go.errors.9"}}},
		}.ToCanon())
		got, err := again()
		said := fmt.Sprintf("%+v %v", got, err)
		if k.live[plugin.OpBuild] != 0 || !strings.Contains(said, "build.requires lists") {
			t.Errorf("asked %v; the check says %s", k.live, said)
		}
	})
}

// TestAKeptPlanNamingAProgramNotGrantedIsRefused: a kept plan names commands
// gragas runs, so it is held to the manifest's grants as a live one is.
func TestAKeptPlanNamingAProgramNotGrantedIsRefused(t *testing.T) {
	t.Parallel()
	keptCheck(t, "build one", func(k *asking, store port.Answers, _ model.ProjectCheck, again func() (model.ProjectCheck, error), _ func() int) {
		plant(t, k, store, plugin.OpPlan, plugin.PlanResponse{
			Steps: []plugin.Step{{Run: &plugin.Run{Program: "never-granted", Argv: []string{"-c"}}}},
		}.ToCanon())
		got, err := again()
		said := fmt.Sprintf("%+v %v", got, err)
		if k.live[plugin.OpPlan] != 0 || !strings.Contains(said, "which is not a grant of the manifest") {
			t.Errorf("asked %v; the check says %s", k.live, said)
		}
	})
}

// TestAnotherBuildOfGragasReadsNothingKept: what one build kept, another does
// not read, and a check with no state folder asks its modules too.
func TestAnotherBuildOfGragasReadsNothingKept(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(k *asking){
		"another build": func(k *asking) {
			store := coreapi.NewKeptAnswers("build two")
			k.ask.Answers, k.current = store, store
		},
		"no state folder": func(k *asking) {
			store := coreapi.NewKeptAnswers("build one")
			k.ask.Answers, k.current, k.ask.Kept = store, store, coreapi.Kept{}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			keptCheck(t, "build one", func(k *asking, _ port.Answers, first model.ProjectCheck, again func() (model.ProjectCheck, error), _ func() int) {
				change(k)
				got, err := again()
				if err != nil {
					t.Fatal(err)
				}
				if k.live[plugin.OpEntries] == 0 || k.live[plugin.OpBuild] == 0 {
					t.Errorf("the modules were asked %v", k.live)
				}
				if !reflect.DeepEqual(got.Findings, first.Findings) {
					t.Errorf("it says %+v, the first %+v", got.Findings, first.Findings)
				}
			})
		})
	}
}

// TestWhatAKeptAnswerIsHeldUnder: an answer is found under its manifest, its
// request and the gragas build, whatever the folder lent to the run is called.
// One that names that folder is not kept.
func TestWhatAKeptAnswerIsHeldUnder(t *testing.T) {
	t.Parallel()
	keptCheck(t, "build one", func(k *asking, store port.Answers, _ model.ProjectCheck, _ func() (model.ProjectCheck, error), _ func() int) {
		m := k.asked[plugin.OpBuild][0].manifest
		other := m
		other.Version += "-other"
		request := func(scratch string) []byte { return []byte(`{"scratch":"` + scratch + `"}`) }
		store.Keep(m, request("/lent/one"), "/lent/one", []byte(`{"ok":{"says":"held"}}`))
		store.Keep(m, []byte("named"), "/lent/one", []byte(`{"ok":{"at":"/lent/one/out"}}`))
		for name, c := range map[string]struct {
			m       plugin.Tool
			request []byte
			scratch string
			found   bool
		}{
			"the same":                    {m, request("/lent/one"), "/lent/one", true},
			"another folder lent":         {m, request("/lent/two"), "/lent/two", true},
			"another manifest":            {other, request("/lent/one"), "/lent/one", false},
			"another request":             {m, []byte(`{}`), "/lent/one", false},
			"an answer naming the folder": {m, []byte("named"), "/lent/one", false},
		} {
			if _, found := store.Kept(c.m, c.request, c.scratch); found != c.found {
				t.Errorf("%s: found %v, want %v", name, found, c.found)
			}
		}
	})
}

// TestTheStoreSaysWhoseAnswersAnEarlierCheckKept: a check's store names the
// modules an earlier check of the project kept answers of, by the same manifest
// and build. What the check itself kept is not of an earlier one.
// Planted failure: Answered true for every module once one has an answer.
func TestTheStoreSaysWhoseAnswersAnEarlierCheckKept(t *testing.T) {
	t.Parallel()
	for build, want := range map[string]bool{"build one": true, "build two": false} {
		t.Run(build, func(t *testing.T) {
			t.Parallel()
			keptCheck(t, "build one", func(k *asking, first port.Answers, _ model.ProjectCheck, again func() (model.ProjectCheck, error), written func() int) {
				m := k.asked[plugin.OpBuild][0].manifest
				if written() == 0 || first.Answered(m) {
					t.Fatalf("the first check kept %d answers; of an earlier one: %v, want false", written(), first.Answered(m))
				}
				store := coreapi.NewKeptAnswers(build)
				k.ask.Answers, k.current = store, store
				if _, err := again(); err != nil {
					t.Fatal(err)
				}
				other := m
				other.Version += "-other"
				if store.Answered(m) != want || store.Answered(other) {
					t.Errorf("the module answered before: %v, want %v; one of another manifest: %v, want false", store.Answered(m), want, store.Answered(other))
				}
			})
		})
	}
}
