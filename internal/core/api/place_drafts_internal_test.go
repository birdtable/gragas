package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestADraftTakesNoIDTheOwnFolderHas: a draft begins with the pin's name, and
// takes no id the own folder has, nor that of another draft.
//
// Risk: the row is pasted and the folder is refused for a second id.
func TestADraftTakesNoIDTheOwnFolderHas(t *testing.T) {
	t.Parallel()
	d := newDrafts("acme", []model.RuleID{"acme.drafts.1", "acme.drafts.3"})
	line := plugin.CompareLine{File: "a.yml", Line: 1, Verdict: plugin.VerdictExtra, Theirs: canon.String("x")}
	d.add("lint", line, held("x: 1"))
	d.add("lint", line, held("x: 1")) // the same line of the same file, asked twice
	line.Line = 2
	d.add("lint", line, held("y: 2"))
	var rows []string
	for _, row := range d.said() {
		rows = append(rows, row(asIs))
	}
	all := strings.Join(rows, "\n")
	for _, want := range []string{`"id":"acme.drafts.2"`, `"id":"acme.drafts.4"`} {
		if !strings.Contains(all, want) {
			t.Errorf("lacks %s:\n%s", want, all)
		}
	}
	if n := len(slices.DeleteFunc(rows, func(r string) bool { return !strings.Contains(r, `"id"`) })); n != 2 {
		t.Errorf("%d rows, want 2:\n%s", n, all)
	}
}

// held is the text of a line as add asks for it.
func held(text string) func() string { return func() string { return text } }

// draftedRows are the rows of d as say lets them be said.
func draftedRows(d *drafts, say func(string) string) string {
	var rows []string
	for _, row := range d.said() {
		rows = append(rows, row(say))
	}
	return strings.Join(rows, "\n")
}

// TestADraftShowsNoListedName: a name that goes over a comma is hidden as the
// row of a weaker line hides it, and a pin's name the list hides drafts under
// the stand-in name.
//
// Risk: the screen shows a name the person listed.
func TestADraftShowsNoListedName(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ listed, pin, text, hidden, want string }{
		{"acme, corp", "demo", `owner: "x acme, corp y"`, "acme, corp", `x <name> y`},
		{"acmecorp", "acmecorp", "max: 3", "acmecorp", `"id":"myproject.drafts.1"`},
	} {
		names, err := format.ParseNames([]byte(c.listed + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		d := newDrafts(c.pin, nil)
		d.add("lint", plugin.CompareLine{File: "a.yml", Line: 1, Theirs: canon.String("x")}, held(c.text))
		got := draftedRows(d, func(s string) string { return textSaid(names, s) })
		if strings.Contains(got, c.hidden) || !strings.Contains(got, c.want) {
			t.Errorf("%s listed:\n%s", c.listed, got)
		}
	}
}

// TestADraftOfALongLineHoldsNoneOfIt: a text past the bound is not put in the
// row, and no mask runs over it.
//
// Risk: a minified config makes a plan of megabytes.
func TestADraftOfALongLineHoldsNoneOfIt(t *testing.T) {
	t.Parallel()
	long := "key: " + strings.Repeat("v", mostSet)
	d := newDrafts("acme", nil)
	d.add("lint", plugin.CompareLine{File: "a.json", Line: 1, Theirs: canon.String("x")}, held(long))
	masked := 0
	got := draftedRows(d, func(s string) string {
		if len(s) > mostSet {
			masked++
		}
		return s
	})
	if strings.Contains(got, "vvvv") || !strings.Contains(got, "write here what it sets") || masked > 0 {
		t.Errorf("masked %d times:\n%.400s", masked, got)
	}
}

// TestALinePastTheBoundIsOnlyCounted: the text of a line that gets no draft is
// not asked for.
//
// Risk: each of many thousand lines splits the whole file again.
func TestALinePastTheBoundIsOnlyCounted(t *testing.T) {
	t.Parallel()
	d, asked := newDrafts("acme", nil), 0
	for n := range mostDrafts + 1 {
		d.add("lint", plugin.CompareLine{File: "a.yml", Line: n + 1, Theirs: canon.String("x")}, func() string {
			asked++
			return "x: 1"
		})
	}
	if asked != mostDrafts {
		t.Errorf("the text was asked for %d times, want %d", asked, mostDrafts)
	}
}
