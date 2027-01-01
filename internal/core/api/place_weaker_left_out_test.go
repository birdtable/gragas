package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnApplyNamesEachToolLeftOutOfTheRecord: upgrade and init, applied with no
// plan shown, name each tool the record leaves out with the plan's reason, and
// say nothing of it where none is left out.
// Risk: the run ends done, check asks for the same command again, and nobody
// reads why.
func TestAnApplyNamesEachToolLeftOutOfTheRecord(t *testing.T) {
	t.Parallel()
	const title = "Tools left out of the record of your weaker lines"
	broken := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := comparingBound(w, root)
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{}, errors.New("it broke")
		}
		return p
	}
	for name, c := range map[string]struct {
		install func(*porttest.World, model.Root) *porttest.StandinPlugin
		want    []string
	}{
		"a comparison that fails": {broken, []string{title + ": standin: it broke"}},
		"nothing left out":        {comparingBound, nil},
	} {
		named := func(t *testing.T, notes []string) {
			t.Helper()
			got := slices.DeleteFunc(slices.Clone(notes), func(note string) bool { return !strings.Contains(note, title) })
			if !slices.Equal(got, c.want) {
				t.Errorf("the notes name %q, want %q", got, c.want)
			}
		}
		t.Run("upgrade, "+name, func(t *testing.T) {
			t.Parallel()
			u, w := heldUpgrade(t, ownThree, c.install)
			ch, refusal, err := upgradeIn(t, w, u)
			if refusal != nil || err != nil {
				t.Fatalf("got %+v, %v; want a plan", refusal, err)
			}
			if out, ok := ch.Preview(t.Context()); !ok {
				t.Fatalf("the plan was not made: %+v", out)
			}
			if got := ch.Apply(t.Context(), ""); got.Word != model.Done {
				t.Fatalf("not applied: %+v", got)
			}
			named(t, ch.Notes())
		})
		t.Run("init, "+name, func(t *testing.T) {
			t.Parallel()
			got := placers()["init"](t, map[string]string{ownAt: ownThree}, c.install)
			if got.word != model.Done {
				t.Fatalf("not applied: %s %s", got.word, got.why)
			}
			named(t, got.notes)
		})
	}
}

// TestAnApplyNamesWhyTheRecordIsNotWritten: where the record cannot be written
// at all, upgrade and init, applied with no plan shown, say why.
// Risk: the run ends done, check asks for the same command again, and nobody
// reads why.
func TestAnApplyNamesWhyTheRecordIsNotWritten(t *testing.T) {
	t.Parallel()
	head := `{"file":"a.go","folder":"","format":1,"kind":"weaker","rule":"std.errors.1","text":"`
	tail := `","theirs":"1","tool":"other"}` + "\n"
	full := head + strings.Repeat("x", release.MaxFile-len(head)-len(tail)-1) + tail
	const want = "The record of your weaker lines is not written: "
	named := func(t *testing.T, notes []string) {
		t.Helper()
		if !slices.ContainsFunc(notes, func(note string) bool {
			return strings.HasPrefix(note, want) && strings.Contains(note, "would be larger than")
		}) {
			t.Errorf("the notes are %q", notes)
		}
	}
	t.Run("upgrade", func(t *testing.T) {
		t.Parallel()
		u, w := heldUpgrade(t, ownThree, comparingBound)
		files := heldFiles(t, w, rootOf(t, w))
		files[weakerFile], files["a.go"] = full, "x"
		w.Seed(upRepo, files)
		ch, refusal, err := upgradeIn(t, w, u)
		if refusal != nil || err != nil {
			t.Fatalf("got %+v, %v; want a plan", refusal, err)
		}
		if out, ok := ch.Preview(t.Context()); !ok {
			t.Fatalf("the plan was not made: %+v", out)
		}
		if got := ch.Apply(t.Context(), ""); got.Word != model.Done {
			t.Fatalf("not applied: %+v", got)
		}
		named(t, ch.Notes())
	})
	t.Run("init", func(t *testing.T) {
		t.Parallel()
		got := placers()["init"](t, map[string]string{ownAt: ownThree, weakerFile: full, "a.go": "x"}, comparingBound)
		if got.word != model.Done {
			t.Fatalf("not applied: %s %s", got.word, got.why)
		}
		named(t, got.notes)
	})
}
