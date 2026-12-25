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
// project whose pin names a place and that keeps no settings of its own, to a
// release whose plugins this machine has not approved, open no plugin for that
// place: as many are opened as with no place named, where upgrade alone reads what
// the installed ones say of themselves. The plan names the file it can't show and
// the line that shows the plugins for approval, and an apply ends not ready on
// that line, with nothing written and nothing approved. With no place named
// nothing waits for a plugin.
//
// Risk: a plugin nobody approved runs for a plan, since the project's pin names a
// place. Planted: the places filled before the approvals are asked for, or by the
// project's own plugins and not the release's.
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
	for command, bring := range bringers("", "") {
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
				return b, joins(b.w, b.root)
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
			line := b.line(t)
			ch = b.change(t)
			out, _ := ch.Preview(t.Context())
			if got, _ := p.Opened(); got != want {
				t.Errorf("the plugin was opened %d times, want the %d of a pin that names no place", got, want)
			}
			const waits = "the places the pin names for standin"
			lines, found := approving(out.Plan)
			if !found || !slices.ContainsFunc(lines, func(l string) bool {
				return strings.HasPrefix(l, placedAt+" is not shown: ") && strings.Contains(l, waits)
			}) {
				t.Errorf("the plan does not say which file it can't show:\n%s", strings.Join(lines, "\n"))
			}
			if why, next, advice := ch.Unanswered(); !strings.Contains(why, waits) || next != line || advice {
				t.Errorf("the plan is unanswered for %q, then %q (advice %v); want the line %q", why, next, advice, line)
			}
			done := b.change(t).Apply(t.Context(), "")
			if done.Word != model.NotReady || done.Refusal == nil || done.Refusal.Hint() != line {
				t.Errorf("the apply ends %q, %+v; want not ready on %q", done.Word, done.Refusal, line)
			}
			b.untouched(t, 0)
		})
	}
}
