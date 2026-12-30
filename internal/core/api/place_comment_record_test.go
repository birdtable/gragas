package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/testing"
)

const (
	commented   = "package main //nolint:a\n"
	commentMark = `{"format":1,"kind":"comment-tool","tool":"standin"}` + "\n"
	commentRow  = `{"file":"main.go","format":1,"kind":"comment","rule":"base.errors.9","text":"package main //nolint:a","tool":"standin"}` + "\n"
)

// TestAnUpgradeWritesTheRecordOfCommentsOnce: an upgrade writes a tool's
// comments that switch a rule off into the record with its mark, the mark
// alone where there is none, drops a comment that is gone, takes in no new
// one, and marks nothing where a tracked file could not be read.
// Risk: a comment written after the record goes in unseen, or "not read" is
// recorded as "none there".
func TestAnUpgradeWritesTheRecordOfCommentsOnce(t *testing.T) {
	t.Parallel()
	setUp := func(t *testing.T, files map[string]string) (upProject, *porttest.World) {
		t.Helper()
		u, w := heldUpgrade(t, ownThree, comparingBound)
		for p, text := range files {
			write(t, w, rootOf(t, w), p, text)
		}
		w.SeedRepo(rootOf(t, w), porttest.Repo{Index: files})
		ask := u.ask
		u.ask = func(a *coreapi.ProjectAsk) {
			ask(a)
			a.Readers.Rows = []coreapi.Reader{{Tool: "standin", Directive: "nolint"}}
		}
		return u, w
	}
	record := func(t *testing.T, w *porttest.World) string {
		t.Helper()
		have, _ := w.File(rootOf(t, w), weakerFile)
		return have
	}
	t.Run("once", func(t *testing.T) {
		t.Parallel()
		u, w := setUp(t, map[string]string{"main.go": commented})
		applyUpgrade(t, w, u)
		if have, want := record(t, w), commentMark+recordedOff+commentRow; !sameRows(have, want) {
			t.Fatalf("the record holds %q, want %q", have, want)
		}
		nothingToUpgrade(t, w, u)
	})
	t.Run("it only shrinks", func(t *testing.T) {
		t.Parallel()
		u, w := setUp(t, map[string]string{"main.go": "package main\n\nvar x = 1 //nolint:a // new\n"})
		// a tool the record lacks is work: the comment that is gone goes, and
		// the one written since stays out
		write(t, w, rootOf(t, w), weakerFile, commentMark+commentRow)
		applyUpgrade(t, w, u)
		if have, want := record(t, w), commentMark+recordedOff; !sameRows(have, want) {
			t.Errorf("the record holds %q, want %q", have, want)
		}
	})
	t.Run("none there", func(t *testing.T) {
		t.Parallel()
		u, w := setUp(t, map[string]string{"main.go": "package main\n"})
		applyUpgrade(t, w, u)
		if have, want := record(t, w), commentMark+recordedOff; !sameRows(have, want) {
			t.Errorf("the record holds %q, want %q", have, want)
		}
	})
	t.Run("a line with a login", func(t *testing.T) {
		t.Parallel()
		u, w := setUp(t, map[string]string{"main.go": "package main //nolint:a https://someone:hunter2@example.com/x\n"})
		applyUpgrade(t, w, u)
		if have := record(t, w); !sameRows(have, recordedOff) {
			t.Errorf("the record holds %q, want no mark of comments", have)
		}
	})
	t.Run("not read", func(t *testing.T) {
		t.Parallel()
		u, w := setUp(t, map[string]string{"main.go": commented})
		w.SeedRepo(rootOf(t, w), porttest.Repo{Index: map[string]string{}})
		sections := applyUpgrade(t, w, u)
		if have := record(t, w); !sameRows(have, recordedOff) {
			t.Errorf("the record holds %q, want no mark of comments", have)
		}
		if !slices.ContainsFunc(sections, func(s model.Section) bool {
			return s.Title == "Your comments that switch a rule off, not recorded"
		}) {
			t.Errorf("the plan does not say why: %+v", sections)
		}
	})
}

// sameRows says whether two records hold the same lines, in any order.
func sameRows(a, b string) bool {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// write puts text at the file p of the project at root in w.
func write(t *testing.T, w *porttest.World, root model.Root, p, text string) {
	t.Helper()
	if err := w.Ports().Writer.Replace(root, p, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

// TestInitWritesTheRecordOfComments: init marks each tool a comment silences
// and writes its comments.
// Risk: a new project has no record, and a comment written later is judged by
// the merge base alone.
func TestInitWritesTheRecordOfComments(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, _, f := projectInitWorldOf(t, tree, "")
	w.SeedAssets(map[string]string{coreapi.ReadersFile: `{"readers":[{"tool":"standin","kind":"count-only","counted":{"directive":"nolint"}}]}`})
	f.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	files := map[string]string{ownAt: ownThree, "main.go": commented}
	root := w.Seed("own", files)
	w.SeedRepo(root, porttest.Repo{Index: files})
	comparingBound(w, root)
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	if got := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); got.Word != model.Done {
		t.Fatalf("not applied: %+v", got)
	}
	have, _ := w.File(root, weakerFile)
	for _, row := range []string{commentMark, commentRow} {
		if !strings.Contains(have, row) {
			t.Errorf("the record holds %q, want the row %q", have, row)
		}
	}
}
