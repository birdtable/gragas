package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradePlanNamesThePlacedFilesThatChange: over a project whose lock
// holds the file 1.0.0 placed, the plan of the move to 1.1.0 says what becomes
// of it, and holds it as an input; one someone changed, or that lies at its
// path and nobody placed, is refused by name before there is a plan. Risk: an
// upgrade that would overwrite a person's file, or a file that changes and
// that the plan is silent on.
func TestAnUpgradePlanNamesThePlacedFilesThatChange(t *testing.T) {
	t.Parallel()
	const before, after = "the lines of 1.0.0\n", "the lines of 1.1.0\n"
	for name, c := range map[string]struct {
		places  map[string]string // by version
		held    string            // what the lock holds of the file, "" for no row
		have    string            // what the project has, "" for no file
		line    string            // the plan's line, "" for no section
		refused string
	}{
		"the release changes it":        {map[string]string{"1.0.0": before, "1.1.0": after}, before, before, "replaced by the release's, for standin", ""},
		"the release leaves it":         {map[string]string{"1.0.0": before, "1.1.0": before}, before, before, "", ""},
		"the release places it no more": {map[string]string{"1.0.0": before}, before, before, "taken away: the release places it no more", ""},
		"the release places it first":   {map[string]string{"1.1.0": after}, "", "", "placed, for standin", ""},
		"it is gone":                    {map[string]string{"1.0.0": before, "1.1.0": after}, before, "", "gone, so it is written again, for standin", ""},
		"nobody placed the same bytes":  {map[string]string{"1.1.0": after}, "", after, "already there with the same bytes, so it is taken over", ""},
		"someone changed it":            {map[string]string{"1.0.0": before, "1.1.0": after}, before, "mine\n", "", `was changed after it was placed, and what it holds that would go is "mine"`},
		"nobody placed it":              {map[string]string{"1.1.0": after}, "", "mine\n", "", `is there and gragas did not place it, and what it holds that would go is "mine"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := builtFor(upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: c.places, files: map[string]string{}}, "1.1.0")
			if c.have != "" {
				u.files[placedAt] = c.have
			}
			if c.held != "" {
				r := u.release(t, "1.0.0")
				u.files[upLock] = holding(upLockOf("1.0.0", porttest.TreeSum(r), r), c.held)
			}
			_, plan, r, err := upgraded(t, u)
			if err != nil {
				t.Fatal(err)
			}
			if c.refused != "" {
				if r == nil || r.Word() != model.Refused || !strings.Contains(r.Observed(), placedAt+" "+c.refused) || !strings.Contains(r.Hint(), placedAt) {
					t.Fatalf("refusal = %+v, want %s refused as %q", r, placedAt, c.refused)
				}
				return
			}
			if r != nil {
				t.Fatalf("refused: %s", r.Observed())
			}
			var lines []string
			for _, s := range plan.Sections {
				if s.Title == project.UpgradePlaced {
					lines = s.Lines
				}
			}
			var want []string
			if c.line != "" {
				want = []string{placedAt + ": " + c.line}
			}
			if !slices.Equal(lines, want) {
				t.Errorf("the plan says %q, want %q", lines, want)
			}
			if !slices.ContainsFunc(plan.Inputs, func(in model.Input) bool { return in.Path == placedAt }) {
				t.Errorf("the plan's inputs are %+v, want %s among them", plan.Inputs, placedAt)
			}
		})
	}
}

// TestAnUpgradeWritesThePlacedFiles: the yes writes each file the release moved
// to places, with the project's own settings merged in again, takes away one it
// places no more, and holds in the lock the digest of what it wrote. The
// project's own settings file keeps its bytes. Risk: a lock at the new release
// over a config of the old one, so a rule of the new release never runs.
func TestAnUpgradeWritesThePlacedFiles(t *testing.T) {
	t.Parallel()
	const before, after = "the lines of 1.3.0\n", "the lines of 1.4.0\n"
	for name, c := range map[string]struct {
		places map[string]string // by version
		held   string            // what the lock holds of the file, "" for no row
		have   string            // what the project has, "" for no file
		own    string            // the project's own settings, "" for none
		want   string            // what the project has after it, "" for no file
	}{
		"the release changes it":                    {map[string]string{"1.3.0": before, "1.4.0": after}, before, before, "", after},
		"the release changes it, with settings":     {map[string]string{"1.3.0": before, "1.4.0": after}, before + ownText, before + ownText, ownText, after + ownText},
		"the release leaves it":                     {map[string]string{"1.3.0": before, "1.4.0": before}, before, before, "", before},
		"the release leaves it, the settings moved": {map[string]string{"1.3.0": before, "1.4.0": before}, before, before, ownText, before + ownText},
		"the release places it no more":             {map[string]string{"1.3.0": before}, before, before, "", ""},
		"the release places it first":               {map[string]string{"1.4.0": after}, "", "", "", after},
		"it is gone":                                {map[string]string{"1.3.0": before, "1.4.0": after}, before, "", "", after},
		"nobody placed the same bytes":              {map[string]string{"1.4.0": after}, "", after, "", after},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := movedPlaces(t, c.places, c.held, c.have, c.own)
			w := upWorld(t, u)
			out := planned(t, w, u).Apply(t.Context(), "")
			if out.Word != model.Done || out.Nothing {
				t.Fatalf("the upgrade ended %+v (%v), want done", out, out.Refusal)
			}
			got := upFiles(w)
			if got[placedAt] != c.want {
				t.Errorf("the placed file is %q, want %q", got[placedAt], c.want)
			}
			if got[ownAt] != c.own {
				t.Errorf("the project's own settings are %q, want them as they were, %q", got[ownAt], c.own)
			}
			r := u.release(t, "1.4.0")
			want := upLockOf("1.4.0", porttest.TreeSum(r), r)
			if c.want != "" {
				want = holding(want, c.want)
			}
			if got[upLock] != want {
				t.Errorf("the lock is\n%s\nwant\n%s", got[upLock], want)
			}
			if h := got[format.ProjectHistoryFile]; strings.Count(h, "\n") != 1 {
				t.Errorf("the history is\n%s\nwant one line", h)
			}
		})
	}
}

// TestAnUpgradeWritesOverNoPlacedFileChangedMeanwhile: a placed file edited
// after the plan was shown ends the yes refused by its name, and nothing of the
// project is written. Risk: an edit lost, or a pin and a lock moved without the
// files they name.
func TestAnUpgradeWritesOverNoPlacedFileChangedMeanwhile(t *testing.T) {
	t.Parallel()
	const before, after = "the lines of 1.3.0\n", "the lines of 1.4.0\n"
	u := movedPlaces(t, map[string]string{"1.3.0": before, "1.4.0": after}, before, before, "")
	w := upWorld(t, u)
	ch := planned(t, w, u)
	if _, ok := ch.Preview(t.Context()); !ok {
		t.Fatal("the plan was not made")
	}
	if err := w.Ports().Writer.Replace(upRepo, placedAt, []byte("mine\n")); err != nil {
		t.Fatal(err)
	}
	files := upFiles(w)
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), placedAt) {
		t.Errorf("the upgrade ended %+v (%v), want it refused over %s", out, out.Refusal, placedAt)
	}
	if now := upFiles(w); !maps.Equal(now, files) {
		t.Errorf("a refused upgrade wrote: %+v", now)
	}
}

// editedAfter is a Tree whose file at is edited right after it is read, once, when
// armed: a person who saves it between an upgrade's read and its write.
type editedAfter struct {
	port.Tree
	at     string
	armed  atomic.Bool
	edited atomic.Bool
	edit   func() error
}

func (e *editedAfter) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	data, err := e.Tree.ReadWithin(root, p, limit, names)
	if err == nil && p == e.at && e.armed.CompareAndSwap(true, false) {
		e.edited.Store(true)
		err = e.edit()
	}
	return data, err
}

// TestAnUpgradeWritesOverNoPlacedFileEditedAfterItWasRead: a placed file saved
// after the yes read it and before anything is written ends the run refused by
// its name, with nothing of the project written, whether the release changes the
// file or leaves it. Risk: an edit lost, or a lock that says of a file what is
// not so any more.
func TestAnUpgradeWritesOverNoPlacedFileEditedAfterItWasRead(t *testing.T) {
	t.Parallel()
	const before = "the lines of 1.3.0\n"
	for name, after := range map[string]string{"the release changes it": "the lines of 1.4.0\n", "the release leaves it": before} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := movedPlaces(t, map[string]string{"1.3.0": before, "1.4.0": after}, before, before, "")
			w := upWorld(t, u)
			p := w.Ports()
			tree := &editedAfter{Tree: p.Tree, at: placedAt, edit: func() error {
				return w.Ports().Writer.Replace(upRepo, placedAt, []byte("mine\n"))
			}}
			p.Tree = tree
			ch, r, err := upgradeWith(t, p, w, u)
			if r != nil || err != nil {
				t.Fatalf("got %+v, %v; want a change", r, err)
			}
			files := upFiles(w)
			files[placedAt] = "mine\n"
			tree.armed.Store(true)
			out := ch.Apply(t.Context(), "")
			if !tree.edited.Load() {
				t.Fatal("the placed file was not edited after the yes read it")
			}
			if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), placedAt+" changed since the plan was made") {
				t.Errorf("the upgrade ended %s (%v), want it refused over %s", out.Word, out.Refusal, placedAt)
			}
			if now := upFiles(w); !maps.Equal(now, files) {
				t.Errorf("the upgrade wrote: %+v", now)
			}
		})
	}
}

// movedPlaces is a project at release 1.3.0 whose source lists 1.4.0: each
// places what places says, the lock holds the placed file as held, and the
// project has it as have and keeps the settings own, each "" for none. The
// plugins 1.4.0 ships are approved.
func movedPlaces(t *testing.T, places map[string]string, held, have, own string) upProject {
	t.Helper()
	u := upProject{lists: []string{"1.3.0", "1.4.0"}, pin: "1.3.0", lock: "1.3.0", places: places, spoil: mergesOwn(), files: map[string]string{}}
	to := u.release(t, "1.4.0")
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		joins(w, rootOf(t, w))
		approvesShipped(w, to)
	}
	if have != "" {
		u.files[placedAt] = have
	}
	if own != "" {
		u.files[ownAt] = own
	}
	if held != "" {
		r := u.release(t, "1.3.0")
		u.files[upLock] = holding(upLockOf("1.3.0", porttest.TreeSum(r), r), held)
	}
	return u
}

// holding is lock, which holds no tool file, with the placed file as text.
func holding(lock, text string) string {
	return strings.Replace(lock, `"tools":[]`, `"tools":[{"digest":"`+digest.Prefixed([]byte(text))+`","path":"`+placedAt+`"}]`, 1)
}

// TestAnUpgradeStopsAtAPlaceTheNewReleaseDoesNotDeclare: where the new release
// places no file, and so nothing is built, a place the pin names that it does
// not declare still ends the upgrade not ready, with the place said as init
// says it. Risk: a project moved to a release that drops what the pin names,
// in silence.
func TestAnUpgradeStopsAtAPlaceTheNewReleaseDoesNotDeclare(t *testing.T) {
	t.Parallel()
	for under, c := range map[string]struct{ list, place string }{"no list": {"", "views"}, "the place listed": {"^views$\n", "<name>"}} {
		t.Run(under, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", files: map[string]string{}}
			pin := upPin("1.0.0", porttest.TreeSum(u.release(t, "1.0.0")))
			u.files[pinFile] = strings.Replace(pin, `"rulebook"`, namedViews+`"rulebook"`, 1)
			if c.list != "" {
				u.ask = func(a *coreapi.ProjectAsk) { a.NamesFile = "/names" }
				u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
					t.Helper()
					w.SeedOutside("/names", c.list)
				}
			}
			_, _, r, err := upgraded(t, u)
			if err != nil {
				t.Fatal(err)
			}
			if want := "the place " + c.place + ", which this release does not know"; r == nil || r.Word() != model.NotReady || !strings.Contains(r.Observed(), want) {
				t.Errorf("refusal = %+v, want not ready over %q", r, want)
			}
		})
	}
}
