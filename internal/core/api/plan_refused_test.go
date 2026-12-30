package coreapi_test

import (
	"errors"
	"fmt"
	"github.com/birdtable/gragas/internal/core/format"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// laterRead is a tree that, once armed, answers each read of the file at with
// other bytes, or with fault when it is set: a release that was in order when
// the change was made and is not when its plan is. The walk that gives a
// release its fingerprint is the Remote's, so it never meets the change.
type laterRead struct {
	port.Tree
	at    string
	fault error
	armed atomic.Bool
	reads atomic.Int32
}

func (l *laterRead) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	data, err := l.Tree.ReadWithin(root, p, limit, names)
	if err != nil || p != l.at || !l.armed.Load() {
		return data, err
	}
	l.reads.Add(1)
	if l.fault != nil {
		return nil, l.fault
	}
	return append(data, '\n'), nil
}

// fetchedInto puts the release 1.0.0 of upFrom, of the content hash sum, into
// the releases cache of w.
func fetchedInto(t *testing.T, w *porttest.World, sum string) {
	t.Helper()
	fetchedFrom(t, w, upFrom, sum)
}

// fetchedFrom is fetchedInto for the release of source.
func fetchedFrom(t *testing.T, w *porttest.World, source, sum string) {
	t.Helper()
	p := w.Ports()
	want := release.Want{Source: source, Version: "1.0.0", ContentHash: sum}
	if _, err := release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, releasesCache, want, nil); err != nil {
		t.Fatalf("Fetch the release: %v", err)
	}
}

// withThePart is book, the stand-in's, with the part base, which the pins here name.
func withThePart(t *testing.T, book string) string {
	t.Helper()
	const partless = "\"structure\": {\n    \"format\": 0\n  }"
	if !strings.Contains(book, partless) {
		t.Fatal("the stand-in bundle has a part now: pin that one")
	}
	return strings.Replace(book, partless,
		`"structure": {"format": 0, "layers": [{"name": "Base", "order": 1, "slug": "bases",
    "parts": [{"concerns": [], "layer": "bases", "name": "Base", "order": 1, "slug": "base"}]}]}`, 1)
}

// parted is a project pinned to and locked at a release of the stand-in that has
// the part its pin names, and the release's content hash.
func parted(t *testing.T) (upProject, string) {
	t.Helper()
	tree := upRelease(t, "1.0.0")
	tree[format.RulebookFile] = withThePart(t, tree[format.RulebookFile])
	sum := porttest.TreeSum(tree)
	return upProject{pin: "1.0.0", files: map[string]string{pinFile: upPin("1.0.0"), upLock: upLockOf("1.0.0", sum, tree)},
		plant: func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			w.SeedFolderRelease(upFrom, "v1.0.0", tree)
		}}, sum
}

// restoreTheLock begins the way on from a release that is not the one the lock holds.
const restoreTheLock = "put .gragas/lock.json back as it was committed"

// waiving asks for a waiver of a rule of the stand-in, through the ports p.
func waiving(t *testing.T, p port.Ports, ask coreapi.ProjectAsk) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	return coreapi.Waive(t.Context(), p, model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1"},
		coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: ask},
		model.WaiveRule{Rule: "std.errors.2", Path: "internal/legacy", Reason: "Old code.", Owner: "team-a", Expiry: "2027-01-01"})
}

// counting asks for a baseline of a rule of the stand-in, through the ports p.
func counting(t *testing.T, p port.Ports, ask coreapi.ProjectAsk) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	ask.Files.Baselines = ".gragas/baselines.json"
	return coreapi.Baseline(t.Context(), p, model.ChangeAsk{Command: "gragas baseline", Applies: "gragas baseline --apply", Who: testWho, Run: "run-1"},
		coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: ask},
		model.CountBaseline{ID: "old-errors", Rule: "std.errors.2", Tool: "standin", Count: 3, Counted: true, Owner: "team-a", ZeroBy: "2027-01-01", Ticket: "acme/api#12"})
}

// TestAReleaseRefusedInThePlanIsToldFromAFault: each plan command reads its
// release again when the plan is made. One that changed since the command
// first read it is a release refused, with the way on where the command names
// one; a disk that fails at that read is a fault, which ends the run failed, or
// an upgrade not ready. Neither writes a file.
// Planted failure: a stop that does not hold the release refused it is over,
// or every error of a plan taken for one.
func TestAReleaseRefusedInThePlanIsToldFromAFault(t *testing.T) {
	t.Parallel()
	const conf = "presets/standin/standin.conf"
	placing := func(t *testing.T) upProject {
		t.Helper()
		u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
		u.files = map[string]string{upLock: presetHolds(t, u, "")}
		return u
	}
	for _, c := range []struct {
		name, at, next string
		onFault        model.Word // how a disk that fails ends it, failed when ""
		change         func(t *testing.T, over func(port.Tree) port.Tree) (*coreapi.Change, *model.Refusal, error)
	}{
		{name: "switch", at: format.RulebookFile, next: restoreTheLock,
			change: func(t *testing.T, over func(port.Tree) port.Tree) (*coreapi.Change, *model.Refusal, error) {
				t.Helper()
				w, _, toHash := switchWorld(t, "fixture-parent", "globex", true)
				w.Instant(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
				p := w.Ports()
				p.Tree = over(p.Tree)
				return coreapi.Switch(t.Context(), p, model.ChangeAsk{Command: "gragas switch", Applies: "gragas switch --apply", Who: testWho, Run: "run-1"}, coreapi.SwitchAsk{
					Start: switchRepo, PinFile: pinFile, Rulebook: "globex", Source: switchTarget, Version: "0.9.0", ContentHash: toHash,
					Project: coreapi.ProjectAsk{Releases: coreapi.Releases{Cache: releasesCache, Contracts: p.Schema}}})
			}},
		{name: "upgrade", at: format.RulebookFile, onFault: model.NotReady, next: restoreTheLock,
			change: func(t *testing.T, over func(port.Tree) port.Tree) (*coreapi.Change, *model.Refusal, error) {
				t.Helper()
				u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0", run: "run-1"}
				w := upWorld(t, u)
				p := w.Ports()
				p.Tree = over(p.Tree)
				return upgradeWith(t, p, w, u)
			}},
		{name: "preset", at: conf, next: "ask the maintainer of fixture-parent to mend release 1.0.0",
			change: func(t *testing.T, over func(port.Tree) port.Tree) (*coreapi.Change, *model.Refusal, error) {
				t.Helper()
				u := placing(t)
				w, root, ask := u.world(t)
				joins(w, root)
				fetchedInto(t, w, porttest.TreeSum(u.release(t, u.pin)))
				p := w.Ports()
				p.Tree = over(p.Tree)
				return coreapi.PresetProject(t.Context(), p, model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "run-1"}, upRepo, pinFile, ask)
			}},
		{name: "waive", at: format.RulebookFile, next: restoreTheLock,
			change: func(t *testing.T, over func(port.Tree) port.Tree) (*coreapi.Change, *model.Refusal, error) {
				t.Helper()
				u, sum := parted(t)
				w, _, ask := u.world(t)
				fetchedInto(t, w, sum)
				p := w.Ports()
				p.Tree = over(p.Tree)
				return waiving(t, p, ask)
			}},
		{name: "baseline", at: format.RulebookFile, next: restoreTheLock,
			change: func(t *testing.T, over func(port.Tree) port.Tree) (*coreapi.Change, *model.Refusal, error) {
				t.Helper()
				u, sum := parted(t)
				w, _, ask := u.world(t)
				fetchedInto(t, w, sum)
				p := w.Ports()
				p.Tree = over(p.Tree)
				return counting(t, p, ask)
			}},
	} {
		for how, fault := range map[string]error{"changed": nil, "a broken disk": errors.New("input/output error")} {
			t.Run(c.name+"/"+how, func(t *testing.T) {
				t.Parallel()
				tree := &laterRead{at: c.at, fault: fault}
				ch, r, err := c.change(t, func(under port.Tree) port.Tree { tree.Tree = under; return tree })
				if r != nil || err != nil {
					t.Fatalf("got %+v, %v; want a change", r, err)
				}
				ch.Confirm("globex") // what a switch asks for; the others ask for no name
				tree.armed.Store(true)
				out := ch.Apply(t.Context(), "")
				want := model.Failed
				if fault != nil && c.onFault != "" {
					want = c.onFault
				}
				if out.Word != want || len(out.Changes) != 0 || tree.reads.Load() == 0 {
					t.Fatalf("outcome = %+v after %d reads, want a plan that could not be made", out, tree.reads.Load())
				}
				next, _, refused := coreapi.OverARefusedRelease(out)
				if refused != (fault == nil) || !strings.HasPrefix(next, c.next) && fault == nil {
					t.Errorf("a release refused %v, next %q (%v); want %v, %q", refused, next, out.Cause, fault == nil, c.next)
				}
			})
		}
	}
}

// firstReads is how each command that reads its release before it plans ends,
// as a refusal or an error, through the ports p: waive, baseline, preset and
// preset --check.
func firstReads() map[string]func(t *testing.T, p port.Ports, ask coreapi.ProjectAsk) (*model.Refusal, error) {
	return map[string]func(t *testing.T, p port.Ports, ask coreapi.ProjectAsk) (*model.Refusal, error){
		"waive": func(t *testing.T, p port.Ports, ask coreapi.ProjectAsk) (*model.Refusal, error) {
			t.Helper()
			_, r, err := waiving(t, p, ask)
			return r, err
		},
		"baseline": func(t *testing.T, p port.Ports, ask coreapi.ProjectAsk) (*model.Refusal, error) {
			t.Helper()
			_, r, err := counting(t, p, ask)
			return r, err
		},
		"preset": func(t *testing.T, p port.Ports, ask coreapi.ProjectAsk) (*model.Refusal, error) {
			t.Helper()
			_, r, err := coreapi.PresetProject(t.Context(), p, model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "run-1"}, upRepo, pinFile, ask)
			return r, err
		},
		"preset --check": func(t *testing.T, p port.Ports, ask coreapi.ProjectAsk) (*model.Refusal, error) {
			t.Helper()
			_, _, err := coreapi.ProjectPresetCheck(t.Context(), p, upRepo, pinFile, ask)
			stop, ok := errors.AsType[*model.PresetStop](err)
			if !ok {
				return nil, err
			}
			if line := strings.HasPrefix(stop.Next, "gragas "); line == stop.Advice {
				t.Errorf("the stop says its way on is advice: %t, and it is %q", stop.Advice, stop.Next)
			}
			r, nerr := model.NewRefusal(stop.Word, stop.Why, nil, stop.Next)
			if nerr != nil {
				t.Fatal(nerr)
			}
			return &r, nil
		},
	}
}

// TestAReleaseRefusedAtTheFirstReadIsRefused: waive, baseline, preset and its
// check end refused over a release gragas refuses, before there is a plan,
// with the way on that mends it. A release that is not there, or that the
// disk does not give, is no refusal: it stays not ready. Planted failure: a
// release refused taken for one that cannot be read, or the other way round.
func TestAReleaseRefusedAtTheFirstReadIsRefused(t *testing.T) {
	t.Parallel()
	for name, ends := range firstReads() {
		t.Run(name+"/changed", func(t *testing.T) {
			t.Parallel()
			u, sum := parted(t)
			w, _, ask := u.world(t)
			fetchedInto(t, w, sum)
			p := w.Ports()
			tree := &laterRead{Tree: p.Tree, at: format.RulebookFile}
			tree.armed.Store(true) // the bundle changes after the release is held to its hash
			p.Tree = tree
			r, err := ends(t, p, ask)
			if err != nil || r == nil {
				t.Fatalf("got %+v, %v; want a refusal", r, err)
			}
			if r.Word() != model.Refused || !strings.Contains(r.Observed(), "refused ("+string(release.FileChanged)+")") || !strings.HasPrefix(r.Hint(), restoreTheLock) {
				t.Errorf("ends %q on %q, next %q; want refused, then %q", r.Word(), r.Observed(), r.Hint(), restoreTheLock)
			}
		})
		t.Run(name+"/a broken disk", func(t *testing.T) {
			t.Parallel()
			u, sum := parted(t)
			w, _, ask := u.world(t)
			fetchedInto(t, w, sum)
			p := w.Ports()
			fault := errors.New("input/output error")
			tree := &laterRead{Tree: p.Tree, at: format.RulebookFile, fault: fault}
			tree.armed.Store(true)
			p.Tree = tree
			r, err := ends(t, p, ask)
			if r != nil || !errors.Is(err, coreapi.ErrNotReady) || !errors.Is(err, fault) {
				t.Errorf("got %+v, %v; want not ready, for the disk's reason", r, err)
			}
		})
		t.Run(name+"/not fetched", func(t *testing.T) {
			t.Parallel()
			u, _ := parted(t)
			w, _, ask := u.world(t)
			r, err := ends(t, w.Ports(), ask)
			if r != nil || !errors.Is(err, coreapi.ErrNotReady) || !errors.Is(err, port.ErrNotFetched) {
				t.Errorf("got %+v, %v; want not ready, the release not fetched", r, err)
			}
		})
	}
}

// TestARunNotPutBackWholeIsNoReleaseRefused: a run that began to write is over
// a release refused only once every file was put back. Planted failure: the
// roll-back not asked for, so a run left open reads as one that touched
// nothing.
func TestARunNotPutBackWholeIsNoReleaseRefused(t *testing.T) {
	t.Parallel()
	over := fmt.Errorf("read the goal: %w", &release.Refused{Cause: release.FileChanged, Msg: "it changed"})
	write, err := model.NewFailure(apply.FailWrite, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		out  coreapi.Outcome
		want bool
	}{
		"put back":            {coreapi.Outcome{Word: model.Failed, Failure: &write, Cause: over, RolledBack: true}, true},
		"not put back":        {coreapi.Outcome{Word: model.Failed, Failure: &write, Cause: errors.Join(over, errors.New("the roll-back did not finish"))}, false},
		"put back, a fault":   {coreapi.Outcome{Word: model.Failed, Failure: &write, Cause: errors.New("input/output error"), RolledBack: true}, false},
		"no cause was handed": {coreapi.Outcome{Word: model.Failed, RolledBack: true}, false},
	} {
		if _, _, got := coreapi.OverARefusedRelease(c.out); got != c.want {
			t.Errorf("%s: a release refused %v, want %v", name, got, c.want)
		}
	}
}
