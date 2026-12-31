package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// rootingWorld is placingWorld where the plugin of standin lets its built file
// stand at the root.
func rootingWorld(t *testing.T) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	tree := placingRelease(t)
	at := "plugins/standin/1.0.0/plugin.json"
	man := strings.Replace(tree[at], `"needs": []`, `"needs": ["root-file"]`, 1)
	tree[at] = strings.Replace(man, `"warning": false, `, `"warning": false, "root_file": "standin.conf", "config": {"files": ["standin.conf", "standin.yml"], "beside": ["package.json"]}, `, 1)
	w, root, f := placingWorld(t, tree)
	rooting(w, root)
	return w, root, f
}

func rooting(w *porttest.World, root model.Root) {
	p := joins(w, root)
	p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureRootFile)
	p.Facts.RootFile = new("standin.conf")
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"standin.conf", "standin.yml"}, Beside: []string{"package.json"}}
}

// TestProjectInitWritesTheFileAtTheRootOnlyOnAYes: the file at the root is
// offered, written and locked only once taken, and over a project's own config
// of the tool it is refused. Risk: a root file nobody asked for, or one that
// replaces or shadows what the project wrote.
func TestProjectInitWritesTheFileAtTheRootOnlyOnAYes(t *testing.T) {
	t.Parallel()
	t.Run("not taken, then taken later", func(t *testing.T) {
		t.Parallel()
		w, root, f := rootingWorld(t)
		for i, take := range []bool{false, true, true} {
			c := newProjectInit(t, w, root, f, true)
			if out, ok := c.Preview(t.Context()); !ok && !out.Nothing {
				t.Fatalf("preview %d = %+v %+v", i, out, out.Refusal)
			}
			offers := c.RootOffers()
			if want := i < 2; (len(offers) == 1) != want {
				t.Fatalf("run %d offers %v", i, offers)
			}
			if take && len(offers) == 1 {
				c.TakeRoot(offers[0])
			}
			if out := c.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("run %d = %+v %+v", i, out, out.Refusal)
			}
			_, there := w.File(root, "standin.conf")
			if _, held := lockTools(t, w, root)["standin.conf"]; there != take || held != take {
				t.Errorf("run %d: the root file is there %v and held %v, want %v", i, there, held, take)
			}
		}
	})
	t.Run("a project set up already, by preset", func(t *testing.T) {
		t.Parallel()
		w, _, f := rootingWorld(t)
		root := w.Seed("setup", map[string]string{".git": "gitdir: elsewhere\n"})
		hosted(w, root)
		rooting(w, root)
		if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("init = %+v %+v", out, out.Refusal)
		}
		c, refused, err := coreapi.PresetProject(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "run-9"}, string(root), ".gragas/pin.json", presetAsk(w, root))
		if err != nil || refused != nil {
			t.Fatal(refused, err)
		}
		if out, ok := c.Preview(t.Context()); !ok && !out.Nothing || len(c.RootOffers()) != 1 {
			t.Fatalf("preview = %+v %+v, offers %v", out, out.Refusal, c.RootOffers())
		}
		c.TakeRoot(c.RootOffers()[0])
		if out := c.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("preset = %+v %+v", out, out.Refusal)
		}
		_, there := w.File(root, "standin.conf")
		if _, held := lockTools(t, w, root)["standin.conf"]; !there || !held {
			t.Errorf("the root file is there %v and held %v", there, held)
		}
	})
	for name, at := range map[string]string{"its own file": "standin.conf", "its own under another name": "standin.yml"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _, f := rootingWorld(t)
			root := w.Seed("taken", map[string]string{at: "mine\n"})
			hosted(w, root)
			rooting(w, root)
			c := newProjectInit(t, w, root, f, true)
			out, ok := c.Preview(t.Context())
			if !ok || len(c.RootOffers()) != 0 {
				t.Fatalf("preview = %+v %+v, offers %v; want no question", out, out.Refusal, c.RootOffers())
			}
			if said := placedLines(out.Plan); !strings.Contains(said, at+" is a file of the project's own") {
				t.Errorf("the plan says %q, want %s named", said, at)
			}
			if out := c.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("outcome = %+v %+v", out, out.Refusal)
			}
			if got, _ := w.File(root, at); got != "mine\n" {
				t.Errorf("%s holds %q", at, got)
			}
		})
	}
	t.Run("its own beside one the lock holds", func(t *testing.T) {
		t.Parallel()
		w, _, f := rootingWorld(t)
		root := w.Seed("setup", map[string]string{".git": "gitdir: elsewhere\n"})
		hosted(w, root)
		rooting(w, root)
		c := newProjectInit(t, w, root, f, true)
		c.Preview(t.Context())
		c.TakeRoot(c.RootOffers()[0])
		if out := c.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("init = %+v %+v", out, out.Refusal)
		}
		w.Link(root, "standin.yml", ".git")
		p, refused, err := coreapi.PresetProject(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "run-9"}, string(root), ".gragas/pin.json", presetAsk(w, root))
		if err != nil || refused != nil {
			t.Fatal(refused, err)
		}
		out := p.Apply(t.Context(), "")
		if out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), "standin.yml is a config of standin") {
			t.Fatalf("outcome = %+v %+v, want standin.yml refused by name", out, out.Refusal)
		}
	})
}

func presetAsk(w *porttest.World, root model.Root) coreapi.ProjectAsk {
	p := w.Ports()
	return coreapi.ProjectAsk{
		Files:       coreapi.ProjectNames{Lock: ".gragas/lock.json", State: ".gragas/state.json"},
		OpenHistory: func() (port.History, error) { return p.History, nil },
		Plugins:     coreapi.AuditPlugins{Plugins: p.Plugins, Root: root},
		Releases:    coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true},
	}
}

// TestUpgradeMovesTheFileAtTheRootTheLockHolds: upgrade builds the root file
// of the target and holds it, asking nothing. Risk: the root file stays at the
// old release's text and check goes red with no command that mends it.
func TestUpgradeMovesTheFileAtTheRootTheLockHolds(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0", "2.0.0"}, pin: "1.0.0", lock: "1.0.0", installed: "2.0.0", run: "run-1",
		places: map[string]string{"1.0.0": "old\n", "2.0.0": "new\n"}}
	u = builtFor(u, "2.0.0")
	u.spoil = append(u.spoil, `"needs": []`, `"needs": ["root-file"]`,
		`"warning": false, `, `"warning": false, "root_file": "standin.conf", "config": {"files": ["standin.conf"], "beside": ["package.json"]}, `)
	plant := u.plant
	u.plant = func(t *testing.T, w *porttest.World, p *porttest.StandinPlugin) {
		t.Helper()
		plant(t, w, p)
		rooting(w, rootOf(t, w))
		// builtFor took the bytes before the manifest named a root file.
		approvesShipped(w, u.release(t, "2.0.0"))
	}
	old := u.release(t, "1.0.0")
	lock := strings.Replace(upLockOf("1.0.0", porttest.TreeSum(old), old), `"tools":[]`,
		`"tools":[{"digest":"`+digest.Prefixed([]byte("old\n"))+`","path":"`+placedAt+`"},{"digest":"`+digest.Prefixed([]byte("old\n"))+`","path":"standin.conf"}]`, 1)
	u.files = map[string]string{upLock: lock, placedAt: "old\n", "standin.conf": "old\n"}
	changed := u
	changed.files = map[string]string{upLock: lock, placedAt: "old\n", "standin.conf": "mine\n"}
	if !coreapi.PlacedChanged(upWorld(t, changed).Ports(), model.Root(upRepo)) {
		t.Error("a changed file at the root is not one preset --fresh replaces")
	}
	w := upWorld(t, u)
	ch, refused, err := upgradeIn(t, w, u)
	if refused != nil || err != nil {
		t.Fatal(refused, err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done || len(ch.RootOffers()) != 0 {
		t.Fatalf("upgrade = %+v %+v, offers %v", out, out.Refusal, ch.RootOffers())
	}
	root := model.Root(upRepo)
	add, hidden := ch.AddPlaced(root, []string{placedAt, "standin.conf", "package.json"}, nil)
	if want := []string{".gragas/presets", "standin.conf"}; hidden || !slices.Equal(add, want) {
		t.Errorf("git add takes %q, %v; want %q", add, hidden, want)
	}
	if got, _ := w.File(root, "standin.conf"); got != "new\n" {
		t.Errorf("the root file holds %q, want the target's", got)
	}
	if held := lockTools(t, w, root)["standin.conf"]; held != digest.Prefixed([]byte("new\n")) {
		t.Errorf("the lock holds the root file at %q", held)
	}
}
