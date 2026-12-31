package coreapi_test

import (
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPluginCommandTypedAgainAfterAKillIsDone: plugin add and plugin upgrade,
// each killed after any one of its writes and typed again, roll the killed run
// back, write the bundle and the lock, and end done the first time.
//
// Risk: what the killed run left is read as the bundle there is, so the command
// that mends the rulebook ends refused. Planted: the files the command may write
// taken from the plan made before the roll-back.
func TestAPluginCommandTypedAgainAfterAKillIsDone(t *testing.T) {
	t.Parallel()
	const added, upgraded = "plugins/standin/1.0.0/plugin.json", "plugins/standin/1.1.0/plugin.json"
	for name, c := range map[string]struct {
		in    []string // the versions installed before
		ask   func(t *testing.T, root model.Root) askFor
		holds string
		gone  string
	}{
		"plugin add": {holds: added, ask: func(t *testing.T, root model.Root) askFor {
			t.Helper()
			return func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
				return coreapi.PluginAddFrom(t.Context(), p, "/work/src/standin/1.0.0", upAsk(root, "gragas plugin add", run))
			}
		}},
		"plugin upgrade": {in: []string{"1.0.0"}, holds: upgraded, gone: added, ask: func(t *testing.T, root model.Root) askFor {
			t.Helper()
			return func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
				return coreapi.PluginUpgradeFrom(t.Context(), p, "/work/src", "standin@1.1.0", upAsk(root, "gragas plugin upgrade", run))
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			deaths := 0
			for n := 1; ; n++ {
				w := porttest.NewWorld(t)
				w.Instant(time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC))
				upSource(w, "/work/src", map[string]string{"1.0.0": grantsOld, "1.1.0": grantsNew})
				root := w.Seed("/work/repo", map[string]string{"keep": "k"})
				installUp(t, w, root, "/work/src", c.in...)
				ask := c.ask(t, root)
				if !diesAfter(t, w, root, n, ask) {
					break
				}
				deaths++
				ch, refused, err := ask(w.Ports(), "again-1")
				if refused != nil || err != nil {
					t.Errorf("killed after %d writes: %s, %v; want a change", n, said(refused), err)
					continue
				}
				out := ch.Apply(t.Context(), "")
				if out.Word != model.Done || out.Nothing || len(out.Recovered) != 1 {
					t.Errorf("killed after %d writes, the run ended %q with %d runs rolled back: %s, %v; want done with one", n, out.Word, len(out.Recovered), said(out.Refusal), out.Cause)
					continue
				}
				if read(t, w, root, c.holds) == "" || !strings.Contains(read(t, w, root, pluginbundle.PluginLockPath), "standin") {
					t.Errorf("killed after %d writes, the bundle or its lock is not there", n)
				}
				if c.gone != "" && read(t, w, root, c.gone) != "" {
					t.Errorf("killed after %d writes, %s is still there", n, c.gone)
				}
			}
			// the bundle's two files and the lock
			if deaths < 3 {
				t.Errorf("killed after %d writes, want 3 or more", deaths)
			}
		})
	}
}

// goneFiles are two files of an older build of the rulebook of upstreamWorld,
// which preset removes.
func goneFiles() map[string]string {
	const marked = "// " + model.PresetMark + "\nold\n"
	return map[string]string{"presets/gone/a.conf": marked, "presets/lint-a/rules/r.conf": marked}
}

// presetWithList is gragas preset in the rulebook root, with a list started: the
// lists are read before the change, as the command does.
func presetWithList(t *testing.T, root model.Root, reads coreapi.AuditPlugins) askFor {
	t.Helper()
	return func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
		var lists coreapi.PresetReport
		if err := coreapi.ReadUpstreamLists(t.Context(), p, root, reads, "lint-a", &lists); err != nil {
			return nil, nil, err
		}
		ask := changeAsk(root, "gragas preset")
		ask.Run = run
		return coreapi.PresetWithLists(t.Context(), p, ask, lists)
	}
}

// presetWhole says what is wrong with the files of root once preset is done: its
// file and the list are there, and those of the older build are not.
func presetWhole(t *testing.T, w *porttest.World, root model.Root) {
	t.Helper()
	for _, at := range []string{presetFile, listFile} {
		if _, there := w.File(root, at); !there {
			t.Errorf("%s is not there", at)
		}
	}
	for at := range goneFiles() {
		if _, there := w.File(root, at); there {
			t.Errorf("%s is still there", at)
		}
	}
}

// TestARulebooksPresetAfterAKillNamesTheLineThatRecovers: gragas preset in a
// rulebook, killed after any one of its writes and typed again, ends not ready
// and names the line that recovers; after that line it writes its files, removes
// those no longer built and ends done.
//
// Risk: half a preset is read as the rulebook's own, or its reader is given no
// way on. Planted: the rulebook read with no look at the open runs.
func TestARulebooksPresetAfterAKillNamesTheLineThatRecovers(t *testing.T) {
	t.Parallel()
	deaths := 0
	for n := 1; ; n++ {
		w, root, reads := upstreamWorld(t, goneFiles(), full()...)
		ask := presetWithList(t, root, reads)
		if !diesAfter(t, w, root, n, ask) {
			break
		}
		deaths++
		ch, refused, err := ask(w.Ports(), "again-1")
		if ch != nil || refused != nil || !coreapi.IsOpenRecord(err) || coreapi.OpenNext(err) != coreapi.RecoverLine {
			t.Errorf("killed after %d writes: change %v, %s, %v; want the open run and the line that recovers", n, ch != nil, said(refused), err)
		}
		if _, _, err := coreapi.Preset(t.Context(), w.Ports(), changeAsk(root, "gragas preset")); !coreapi.IsOpenRecord(err) {
			t.Errorf("killed after %d writes, with no list: %v; want the open run", n, err)
		}
		got, err := coreapi.JournalRecover(t.Context(), w.Ports(), root, model.RecoverAsk{Run: "recover-1", Engine: "1"})
		if err != nil || got.Word != model.Done || len(got.Recovered) != 1 {
			t.Fatalf("killed after %d writes, the line that recovers: %+v, %v; want done with one run rolled back", n, got, err)
		}
		appliedOf(t, w.Ports(), "again-2", ask)
		presetWhole(t, w, root)
	}
	// the preset file, the list and the two files removed
	if deaths != 4 {
		t.Errorf("killed after %d writes, want 4", deaths)
	}
}

// TestARulebooksPresetWritesWhatChangedAfterItWasRead: a preset planned over a
// whole rulebook, whose files another run changes before this one has the lock,
// writes what is then missing, removes what is then no longer built and ends done.
//
// Risk: a file that changed between the two readings is missing from those the
// command may write, so the line that mends the rulebook ends refused. Planted:
// those files taken from the first plan.
func TestARulebooksPresetWritesWhatChangedAfterItWasRead(t *testing.T) {
	t.Parallel()
	w, root, reads := upstreamWorld(t, nil, full()...)
	ask := presetWithList(t, root, reads)
	appliedOf(t, w.Ports(), "first-1", ask)
	ch, refused, err := ask(w.Ports(), "again-1")
	if refused != nil || err != nil {
		t.Fatalf("got %s, %v; want a change", said(refused), err)
	}
	other, err := w.Ports().FileJournal.Begin(root, "other-1", extraOf(t, model.RunExtra{Command: "gragas preset", Plan: "ab"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{presetFile, listFile} {
		if err := other.Remove(at); err != nil {
			t.Fatal(err)
		}
	}
	for at, data := range goneFiles() {
		if err := other.Replace(at, []byte(data), ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := other.Done(); err != nil {
		t.Fatal(err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Errorf("the run ended %q, nothing to write %v: %s, %v; want done", out.Word, out.Nothing, said(out.Refusal), out.Cause)
	}
	presetWhole(t, w, root)
}

// TestARulebooksPresetIsRefusedOverAListSavedAfterItWasRead: an upstream list a
// person saves once preset has read the lists, and before it has the lock, ends
// the run refused: it names the file and the same line again, no file is written,
// and the list keeps the person's bytes. A dry run shows its plan as before. Typed
// again it keeps the person's sets and ends done.
//
// Risk: the sets preset read are written over the ones the person saved, and
// nothing says so. Planted: the list's digest not compared, for a list that was
// there and for one that was not.
func TestARulebooksPresetIsRefusedOverAListSavedAfterItWasRead(t *testing.T) {
	t.Parallel()
	const (
		old   = `{"version":2,"tool":"lint-a","tool_version":"1.0.0","sets":[{"preset":"base","entries":["alpha"]}],"observed":["alpha"]}`
		saved = `{"version":2,"tool":"lint-a","tool_version":"1.0.0","sets":[{"preset":"mine","entries":["alpha"]}],"observed":["alpha"]}`
	)
	for name, before := range map[string]map[string]string{
		"a list that was there":     {listFile: old},
		"a list that was not there": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, reads := upstreamWorld(t, before, full()...)
			ask := presetWithList(t, root, reads)
			ch, refused, err := ask(w.Ports(), "first-1")
			if refused != nil || err != nil {
				t.Fatalf("got %s, %v; want a change", said(refused), err)
			}
			if err := w.Ports().Writer.Replace(root, listFile, []byte(saved)); err != nil {
				t.Fatal(err)
			}
			if out, ok := ch.Preview(t.Context()); !ok {
				t.Errorf("the dry run ended %q: %s, %v; want the plan", out.Word, said(out.Refusal), out.Cause)
			}
			out := ch.Apply(t.Context(), "")
			if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), listFile) || out.Refusal.Hint() != "gragas preset --apply" {
				t.Errorf("the run ended %q: %s, %v; want refused, naming %s and the same line again", out.Word, said(out.Refusal), out.Cause, listFile)
			}
			if got := read(t, w, root, listFile); got != saved {
				t.Errorf("the list is now %s, want the person's bytes", got)
			}
			if _, there := w.File(root, presetFile); there {
				t.Errorf("%s was written", presetFile)
			}
			appliedOf(t, w.Ports(), "again-1", ask)
			if got := read(t, w, root, listFile); !strings.Contains(got, `"preset": "mine"`) || !strings.Contains(got, `"zeta"`) {
				t.Errorf("typed again, the list is %s, want the person's sets and every entry", got)
			}
		})
	}
}

// TestARulebooksPresetWritesNowhereElse: a file outside presets/<tool>/ and the
// rulebook's upstream/<tool>.flat.json is refused, and nothing is written, though
// the plan names it.
//
// Risk: a plan is held to its own paths, so nothing it names is ever outside.
// Planted: the places widened to the whole rulebook, and to the plan's own paths.
func TestARulebooksPresetWritesNowhereElse(t *testing.T) {
	t.Parallel()
	for _, at := range []string{
		"README.md",
		"book/rulebook.json.new",
		"presets/top.conf",
		"upstream/lint-a.flat.json",
		"book/upstream/lint-a.json",
		"book/upstream/below/lint-a.flat.json",
		"book/presets/lint-a/standin.conf",
	} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			w, root, _ := upstreamWorld(t, nil)
			ch, refused, err := coreapi.PresetWithLists(t.Context(), w.Ports(), changeAsk(root, "gragas preset"), coreapi.ListsAt(at))
			if refused != nil || err != nil {
				t.Fatalf("got %s, %v; want a change", said(refused), err)
			}
			out := ch.Apply(t.Context(), "")
			if out.Word != model.Refused || !strings.Contains(said(out.Refusal), at+" is outside the files this command writes") {
				t.Errorf("the run ended %q: %s, %v; want %s refused", out.Word, said(out.Refusal), out.Cause, at)
			}
			for _, f := range []string{at, presetFile} {
				if _, there := w.File(root, f); there {
					t.Errorf("%s was written", f)
				}
			}
		})
	}
}

// TestAPresetAfterAKilledSwitchRecordsTheReleaseItWrote: a switch killed once its
// lock is written is rolled back by the next preset, whose line of the project's
// history names the release the project is at again.
//
// Risk: the history says that files of a release were placed that never was the
// project's. Planted: the line made from the reading before the roll-back.
func TestAPresetAfterAKilledSwitchRecordsTheReleaseItWrote(t *testing.T) {
	t.Parallel()
	s := swProject{ships: func(files map[string]string) {
		shipsPlugin(t, files, "standin", places, mergesOwn()...)
		files["presets/standin/standin.conf"] = placedText
	}}
	s.plant = func(w *porttest.World) {
		joins(w, rootOf(t, w))
		approvesShipped(w, s.arrived(t))
	}
	n := 0
	var w *porttest.World
	for held := ""; !strings.Contains(held, `"release":"globex"`); held, _ = w.File(upRepo, upLock) {
		n++
		w = s.world(t)
		if !s.killedAt(t, w, n) {
			t.Fatal("the switch ended before its lock was written")
		}
	}
	ch, refused, err := coreapi.PresetProject(t.Context(), w.Ports(),
		model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "again-1"}, upRepo, pinFile, upProject{}.asked(w))
	if refused != nil || err != nil {
		t.Fatal(said(refused), err)
	}
	endsDone(t, w, upRepo, ch.Apply(t.Context(), ""))
	got, _ := w.File(upRepo, format.ProjectHistoryFile)
	if !strings.Contains(got, "release:fixture-parent@1.0.0") || strings.Contains(got, "globex") {
		t.Errorf("the history says %q, want the release fixture-parent 1.0.0 alone", got)
	}
}

// TestAPluginUpgradeRefusedOverAKilledRunIsRefusedAfterTheRollBack: an upgrade
// that is refused whatever the killed run left is not ready as a preview, and
// applied it rolls that run back and is refused with the line to type.
//
// Risk: the refusal put off by the open run is lost, and an older version is
// written over a newer one. Planted: the plan's error ends the run as it is.
func TestAPluginUpgradeRefusedOverAKilledRunIsRefusedAfterTheRollBack(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Instant(time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC))
	upSource(w, "/work/src", map[string]string{"1.1.0": grantsOld, "1.2.0": grantsOld})
	upSource(w, "/work/older", map[string]string{"1.0.0": grantsOld})
	root := w.Seed("/work/repo", map[string]string{"keep": "k"})
	installUp(t, w, root, "/work/src", "1.1.0")
	if !diesAfter(t, w, root, 1, func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
		return coreapi.PluginAddFrom(t.Context(), p, "/work/src/standin/1.2.0", upAsk(root, "gragas plugin add", run))
	}) {
		t.Fatal("the add ended before its first write")
	}
	upgrade := func(run string) *coreapi.Change {
		ch, refused, err := coreapi.PluginUpgradeFrom(t.Context(), w.Ports(), "/work/older", "standin", upAsk(root, "gragas plugin upgrade", run))
		if refused != nil || err != nil {
			t.Fatalf("got %s, %v; want a change", said(refused), err)
		}
		return ch
	}
	if out, ok := upgrade("again-1").Preview(t.Context()); ok || out.Word != model.NotReady {
		t.Errorf("the preview ended %q, want not ready", out.Word)
	}
	out := upgrade("again-2").Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil || out.Refusal.Hint() != "gragas plugin list" || len(out.Recovered) != 1 {
		t.Errorf("the run ended %q with %d runs rolled back: %s, %v; want refused with one", out.Word, len(out.Recovered), said(out.Refusal), out.Cause)
	}
	if read(t, w, root, "plugins/standin/1.0.0/plugin.json") != "" || read(t, w, root, "plugins/standin/1.1.0/plugin.json") == "" {
		t.Error("the older version was written, or the newer one is gone")
	}
}

// TestAPluginUpgradeOverAKilledAddOfTheOnlyVersionIsRefused: plugin upgrade typed
// after a plugin add of the only version was killed rolls that add back, and is
// then refused with the line that adds the plugin, whichever write it died after.
//
// Risk: once the killed add's lock is written the first plan is made, and the
// second ends failed with no way on. Planted: the refusal of the second plan
// given only where the first was refused too.
func TestAPluginUpgradeOverAKilledAddOfTheOnlyVersionIsRefused(t *testing.T) {
	t.Parallel()
	deaths := 0
	for n := 1; ; n++ {
		w := porttest.NewWorld(t)
		w.Instant(time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC))
		upSource(w, "/work/src", map[string]string{"1.0.0": grantsOld, "1.1.0": grantsOld})
		root := w.Seed("/work/repo", map[string]string{"keep": "k"})
		if !diesAfter(t, w, root, n, func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginAddFrom(t.Context(), p, "/work/src/standin/1.0.0", upAsk(root, "gragas plugin add", run))
		}) {
			break
		}
		deaths++
		ch, refused, err := coreapi.PluginUpgradeFrom(t.Context(), w.Ports(), "/work/src", "standin", upAsk(root, "gragas plugin upgrade", "again-1"))
		if refused != nil || err != nil {
			t.Errorf("killed after %d writes: %s, %v; want a change", n, said(refused), err)
			continue
		}
		out := ch.Apply(t.Context(), "")
		if out.Word != model.Refused || out.Refusal == nil || out.Refusal.Hint() != "gragas plugin add /work/src/standin/1.1.0" || len(out.Recovered) != 1 {
			t.Errorf("killed after %d writes, the run ended %q with %d runs rolled back: %s, %v; want refused with one, and the line that adds the plugin", n, out.Word, len(out.Recovered), said(out.Refusal), out.Cause)
		}
		for _, at := range []string{pluginbundle.PluginLockPath, "plugins/standin/1.0.0/plugin.json", "plugins/standin/1.1.0/plugin.json"} {
			if _, there := w.File(root, at); there {
				t.Errorf("killed after %d writes, %s is there", n, at)
			}
		}
	}
	// the bundle's two files and the lock
	if deaths < 3 {
		t.Errorf("killed after %d writes, want 3 or more", deaths)
	}
}

// TestAPluginIsNotAddedWhereTheRollBackBringsAPin: in a project whose leave was
// killed once it had taken the pin away, plugin add and plugin upgrade roll it
// back and are then refused as in any project that pins a release, and neither
// the bundle nor the plugin lock is written.
//
// Risk: the pin is looked for before the roll-back alone, so a plugin lies in a
// project where no command reads it. Planted: the second question left out of
// either plan.
func TestAPluginIsNotAddedWhereTheRollBackBringsAPin(t *testing.T) {
	t.Parallel()
	next := map[string]string{"add": "gragas plugin approve --from-lock", "upgrade": "gragas upgrade"}
	for command, line := range next {
		for _, installed := range []bool{false, true} {
			name := command
			if installed {
				name += ", an older version there"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				_, sum := shippedZed()
				w, b, _ := pinnedPlugins(t, zedRow(sum), nil)
				p := heldPorts(w, b)
				const root = model.Root("/proj")
				upSource(w, "/work/older", map[string]string{"0.9.0": grantsOld})
				upSource(w, "/work/src", map[string]string{"1.0.0": grantsOld})
				if installed {
					installUp(t, w, root, "/work/older", "0.9.0")
				}
				lock, _ := w.File(root, pluginbundle.PluginLockPath)
				leave, err := w.Ports().FileJournal.Begin(root, "killed-1", extraOf(t, model.RunExtra{Command: "gragas leave", Plan: "ab"}))
				if err != nil {
					t.Fatal(err)
				}
				if err := leave.Remove(pinFile); err != nil {
					t.Fatal(err)
				}
				w.Kill(root)
				ch, refused, err := added(t, p, root, "/work/src", "")[command]()
				if refused != nil || err != nil {
					t.Fatalf("got %s, %v; want a change", said(refused), err)
				}
				out := ch.Apply(t.Context(), "")
				if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), "pins release 0.9.0 of example") || out.Refusal.Hint() != line || len(out.Recovered) != 1 {
					t.Errorf("the run ended %q with %d runs rolled back: %s, %v; want refused with one, next %q", out.Word, len(out.Recovered), said(out.Refusal), out.Cause, line)
				}
				if _, there := w.File(root, pinFile); !there {
					t.Error("the pin is not back")
				}
				if now, _ := w.File(root, pluginbundle.PluginLockPath); now != lock {
					t.Errorf("the plugin lock is now %q, want %q", now, lock)
				}
				if _, there := w.File(root, "plugins/standin/1.0.0/plugin.json"); there {
					t.Error("the bundle was written")
				}
			})
		}
	}
}
