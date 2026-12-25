package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// fillsViews has each release w holds declare the place views, and hold a rule
// whose entry for standin that place goes into.
func fillsViews(w *porttest.World) {
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		if !ok {
			return book, false
		}
		book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
		book.Rules[0].Bindings = append(book.Rules[0].Bindings, model.Binding{Tool: "standin", Target: "source", Key: "k",
			Value: true, Severity: model.SeverityError, Rung: 1, RunPoint: "commit",
			Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}})
		return book, true
	})
}

// TestAPlanWithAPlaceNamedOpensNoPluginBeforeTheApproval: init and upgrade, in a
// project whose pin names a place, to a release whose plugins build no file and
// that this machine has not approved, open no plugin for that place: as many are
// opened as with no place named. Nothing waits, and the apply is done.
//
// Risk: a plugin nobody approved runs for a plan, since the project's pin names a
// place. Planted: the places filled by the release's plugins before the approval.
func TestAPlanWithAPlaceNamedOpensNoPluginBeforeTheApproval(t *testing.T) {
	t.Parallel()
	pins := map[string]func(t *testing.T) string{
		"init": func(t *testing.T) string {
			t.Helper()
			return handPin(porttest.TreeSum(sourceTree()))
		},
		"upgrade": func(t *testing.T) string {
			t.Helper()
			return upPin("1.0.0", porttest.TreeSum(upRelease(t, "1.0.0")))
		},
	}
	for command, bring := range bringersOf("", "", false, true) {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			pin := pins[command](t)
			// over is the project with the pin text in it, and its plugin for standin
			over := func(text string) (bringing, *porttest.StandinPlugin) {
				b := bring(t, map[string]string{pinFile: text})
				if command == "init" {
					b.w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", sourceTree())
				}
				fillsViews(b.w)
				return b, servedBy(b.w, b.root, "standin", "1.0.0", "standin")
			}

			plain, p := over(pin)
			ch := plain.change(t)
			if out, ok := ch.Preview(t.Context()); !ok {
				t.Fatalf("no plan with no place named: %s, %+v, %v", out.Word, out.Refusal, out.Cause)
			}
			if why, _, _ := ch.Unanswered(); why != "" {
				t.Errorf("with no place named the plan is unanswered for %q", why)
			}
			want, _ := p.Opened()
			if command == "init" && want != 0 {
				t.Errorf("init opened the plugin %d times with no place named", want)
			}

			b, p := over(strings.Replace(pin, `"rulebook"`, namedViews+`"rulebook"`, 1))
			ch = b.change(t)
			if out, ok := ch.Preview(t.Context()); !ok {
				t.Fatalf("no plan with a place named: %s, %+v, %v", out.Word, out.Refusal, out.Cause)
			}
			if got, _ := p.Opened(); got != want {
				t.Errorf("the plugin was opened %d times, want the %d of a pin that names no place", got, want)
			}
			if why, _, _ := ch.Unanswered(); why != "" {
				t.Errorf("with a place named the plan is unanswered for %q", why)
			}
			if done := b.change(t).Apply(t.Context(), ""); done.Word != model.Done {
				t.Errorf("the apply ends %q, %+v", done.Word, done.Refusal)
			}
		})
	}
}
