package coreapi_test

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// presetHolds is the lock of u's release 1.0.0 with the file placed in it at
// the digest of text, or with no tool file for "".
func presetHolds(t *testing.T, u upProject, text string) string {
	t.Helper()
	r := u.release(t, "1.0.0")
	lock := upLockOf("1.0.0", porttest.TreeSum(r), r)
	if text == "" {
		return lock
	}
	return strings.Replace(lock, `"tools":[]`, `"tools":[{"digest":"`+digest.Prefixed([]byte(text))+`","path":"`+placedAt+`"}]`, 1)
}

// presetIn is u's project with its release in the cache, the check of its
// placed files and the change that places them, each run in the folder in of
// the repository.
func presetIn(t *testing.T, u upProject, in ...string) (w *porttest.World, root model.Root, check func() (coreapi.PresetReport, error), change func() (*coreapi.Change, error)) {
	t.Helper()
	w, root, ask := u.world(t)
	if !u.bare {
		joins(w, root)
	}
	start := path.Join(append([]string{upRepo}, in...)...)
	p := w.Ports()
	if u.pin != "" {
		want := release.Want{Source: upFrom, Version: u.pin, ContentHash: porttest.TreeSum(u.release(t, u.pin))}
		if _, err := release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, releasesCache, want, nil); err != nil {
			t.Fatalf("Fetch the release: %v", err)
		}
	}
	ask.Releases.Fetch = false
	check = func() (coreapi.PresetReport, error) {
		rep, _, err := coreapi.ProjectPresetCheck(t.Context(), p, start, pinFile, ask)
		return rep, err
	}
	runs := 0
	change = func() (*coreapi.Change, error) {
		runs++
		ch, r, err := coreapi.PresetProject(t.Context(), p, model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: fmt.Sprintf("run-%d", runs)}, start, pinFile, ask)
		if r != nil {
			t.Fatalf("refused before there is a change: %s", r.Observed())
		}
		return ch, err
	}
	return w, root, check, change
}

// TestPresetInAProjectPlacesTheFilesOfTheLocksRelease: preset --apply writes
// the file the lock's release places where it is not there, is another
// release's as placed, or is there and the lock does not hold it, and the lock
// holds its digest after; the check names it before and not after. Risk: a
// tool left reading a file of another release, or a lock that no check of the
// file can be held to.
func TestPresetInAProjectPlacesTheFilesOfTheLocksRelease(t *testing.T) {
	t.Parallel()
	const old = "the lines of a release before\n"
	for name, c := range map[string]struct {
		held, have string // what the lock holds and the project has, "" for none
		first      string // why the check says it differs, "" for the same
		line       string // the plan's line, "" for nothing to do
	}{
		"it is gone":               {placedText, "", "it is not there", "gone, so it is written again, for standin"},
		"it was never placed":      {"", "", "it is not there", "placed, for standin"},
		"another release placed":   {old, old, "line 1 holds", "replaced by the release's, for standin"},
		"the lock does not say it": {"", placedText, "", "already there with the same bytes, so it is taken over"},
		"it is as placed":          {placedText, placedText, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
			u.files = map[string]string{upLock: presetHolds(t, u, c.held), placedAt: c.have}
			w, root, check, change := presetIn(t, u)
			rep, err := check()
			if err != nil || rep.Compared != 1 || len(rep.Files) != 1 {
				t.Fatalf("the check answers %+v, %v; want the one file compared", rep, err)
			}
			if got := rep.Files[0]; got.Path != placedAt || (got.State == coreapi.PresetSame) != (c.first == "") || !strings.HasPrefix(got.First, c.first) {
				t.Errorf("the check says %+v, want %q", got, c.first)
			}
			ch, err := change()
			if err != nil {
				t.Fatal(err)
			}
			out := ch.Apply(t.Context(), "")
			if out.Word != model.Done {
				t.Fatalf("outcome = %+v", out)
			}
			want := ""
			if c.line != "" {
				want = placedAt + ": " + c.line
			}
			if got := placedLines(out.Plan); got != want {
				t.Errorf("the plan says %q, want %q", got, want)
			}
			if got, _ := w.File(root, placedAt); got != placedText {
				t.Errorf("%s holds %q, want the release's bytes", placedAt, got)
			}
			if held := lockTools(t, w, root); len(held) != 1 || held[placedAt] != digest.Prefixed([]byte(placedText)) {
				t.Errorf("the lock holds the tool files %v, want %s alone", held, placedAt)
			}
			if lock, _ := w.File(root, upLock); !strings.Contains(lock, `"fingerprint":"`+porttest.TreeSum(u.release(t, "1.0.0"))) {
				t.Errorf("the lock lost what it held of the release:\n%s", lock)
			}
			if rep, err = check(); err != nil || rep.Files[0].State != coreapi.PresetSame {
				t.Errorf("after the apply the check answers %+v, %v", rep, err)
			}
		})
	}
}

// TestPresetInAProjectRefusesAFileSomeoneChanged: a placed file with other
// bytes than the lock holds, and one behind a link, differ in the check and
// refuse the apply by name, and neither the file nor the lock is written.
// Risk: a person's lines lost to a preset written again.
func TestPresetInAProjectRefusesAFileSomeoneChanged(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		plant func(w *porttest.World, root model.Root)
		says  string
	}{
		"other bytes": {nil, `was changed after it was placed, and what it holds that would go is "mine"`},
		"a link": {func(w *porttest.World, root model.Root) {
			if err := w.Ports().Writer.Remove(root, placedAt); err != nil {
				t.Error(err)
			}
			w.Link(root, placedAt, "../../../mine.conf")
		}, "is a link"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
			lock := presetHolds(t, u, placedText)
			u.files = map[string]string{upLock: lock, placedAt: "mine\n", "mine.conf": "mine\n"}
			w, root, check, change := presetIn(t, u)
			if c.plant != nil {
				c.plant(w, root)
			}
			if rep, err := check(); err != nil || rep.Files[0].State != coreapi.PresetDiffers {
				t.Errorf("the check answers %+v, %v; want the file to differ", rep, err)
			}
			ch, err := change()
			if err != nil {
				t.Fatal(err)
			}
			out := ch.Apply(t.Context(), "")
			if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), placedAt+" "+c.says) || !strings.Contains(out.Refusal.Hint(), placedAt) {
				t.Fatalf("outcome = %+v, want %s refused as %q", out, placedAt, c.says)
			}
			if got, _ := w.File(root, "mine.conf"); got != "mine\n" {
				t.Errorf("mine.conf holds %q", got)
			}
			if got, _ := w.File(root, upLock); got != lock {
				t.Errorf("the lock was written:\n%s", got)
			}
		})
	}
}

// TestALockThatMovedUnderAPresetsPlanRefusesTheYes: the lock the plan was made
// from is held until the write. Risk: the files of one release beside a lock
// of another.
func TestALockThatMovedUnderAPresetsPlanRefusesTheYes(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
	u.files = map[string]string{upLock: presetHolds(t, u, placedText)}
	w, root, _, change := presetIn(t, u)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	for _, f := range []string{upLock, pinFile} {
		if !slices.ContainsFunc(out.Plan.Inputs, func(in model.Input) bool { return in.Path == f && in.Digest != "" }) {
			t.Errorf("the plan's inputs are %+v, want %s among them", out.Plan.Inputs, f)
		}
	}
	if err := w.Ports().Writer.Replace(root, upLock, []byte(presetHolds(t, u, ""))); err != nil {
		t.Fatal(err)
	}
	if out = ch.Apply(t.Context(), out.Plan.Digest); out.Word == model.Done {
		t.Fatalf("outcome = %+v, want the yes refused", out)
	}
	if _, there := w.File(root, placedAt); there {
		t.Error("the file was placed")
	}
}

// TestPresetInAProjectWithNothingToPlaceIsNotReady: a release that places no
// file, a project with no lock and a pin that names a folder are not ready,
// each with its own way on. A release whose plugin is not its own is refused.
// Risk: a check that compared nothing and ended green.
func TestPresetInAProjectWithNothingToPlaceIsNotReady(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		u          upProject
		noLock     bool
		says, next string
	}{
		"no file placed": {upProject{lists: []string{"1.0.0"}, pin: "1.0.0"}, false, "places no file in a project", "gragas status"},
		"no lock":        {upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}, true, "no lock beside the pin holds a release", "gragas init"},
		"a folder": {upProject{files: map[string]string{pinFile: `{"format":1,"rulebook":"fixture-parent","source":"book","tags":["part:base"]}` + "\n"}},
			true, "names a folder", "gragas status"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if !c.noLock {
				c.u.files = map[string]string{upLock: presetHolds(t, c.u, "")}
			}
			_, _, check, change := presetIn(t, c.u)
			_, cerr := check()
			_, err := change()
			if name == "no lock" {
				// the reading of the project stops here, before anything of preset's
				for _, err := range []error{cerr, err} {
					if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), "put "+upLock+" back") || !strings.Contains(err.Error(), "run "+c.next) {
						t.Errorf("got %v, want not ready with %q, then the line to type %s", err, c.says, c.next)
					}
				}
				return
			}
			for _, err := range []error{cerr, err} {
				stop, ok := errors.AsType[*model.PresetStop](err)
				if !ok || stop.Word != model.NotReady || !strings.Contains(stop.Why, c.says) || stop.Next != c.next || stop.Advice {
					t.Errorf("got %v, want not ready with %q, then the line to type %s", err, c.says, c.next)
				}
			}
		})
	}
}

// TestPresetRefusesAReleaseWhosePluginIsNotItsOwn: a release with a plugin
// whose manifest is another's places nothing, and the refusal names the
// release. Risk: a path or a file named by a manifest nobody judged.
func TestPresetRefusesAReleaseWhosePluginIsNotItsOwn(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: []string{`"version": "1.0.0"`, `"version": "1.0.1"`}}
	u.files = map[string]string{upLock: presetHolds(t, u, placedText)}
	w, root, check, _ := presetIn(t, u)
	_, err := check()
	stop, ok := errors.AsType[*model.PresetStop](err)
	if !ok || stop.Word != model.Refused || !strings.Contains(stop.Why, "release 1.0.0 of fixture-parent") || !strings.Contains(stop.Next, "maintainer") || !stop.Advice {
		t.Errorf("got %v, want the release refused by name, and advice", err)
	}
	if _, there := w.File(root, placedAt); there {
		t.Error("the file was placed")
	}
}

// TestAPresetsCallOverItsLimitWritesNothing: a plugin's call that goes over a
// limit while preset --apply merges the project's own settings ends the run
// with no change to make, so no file is written. Risk: a file placed without
// the project's lines, or with part of them.
func TestAPresetsCallOverItsLimitWritesNothing(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
	u.files = map[string]string{upLock: presetHolds(t, u, ""), ownAt: ownText}
	w, root, _, change := presetIn(t, u)
	joins(w, root).OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
		return plugin.BuildResponse{}, &plugin.LimitError{What: plugin.LimitTime}
	}
	ch, err := change()
	if _, over := errors.AsType[*plugin.LimitError](err); !over || ch != nil {
		t.Fatalf("got the change %v, %v; want none, and the limit", ch, err)
	}
	if _, there := w.File(root, placedAt); there {
		t.Errorf("%s was written", placedAt)
	}
}
