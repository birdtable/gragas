package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestAValueOnACheckOfTheBaseIsNotChanged: a value changed on a binding of a
// check taken from the base is refused, and so is a binding of the
// rulebook's own on one. Another value, a level and a rule left out are not.
// Risk: a release says a value is enforced that no code ran.
func TestAValueOnACheckOfTheBaseIsNotChanged(t *testing.T) {
	t.Parallel()
	taken := takenCode{rows: []model.CheckerRecord{{Name: "theirs"}}}
	kept := []model.Rule{{ID: "base.a.1", Bindings: []model.Binding{
		{Tool: "lint", Key: "theirs", Checker: "theirs"},
		{Tool: "lint", Key: "max"},
	}}}
	value := func(key string) []project.BaseDifference {
		return []project.BaseDifference{{Rule: "base.a.1", Kind: project.DiffValue, Tool: "lint", Key: key}}
	}
	for name, c := range map[string]struct {
		diffs []project.BaseDifference
		own   map[string]bool
		says  string
	}{
		"a value of the check": {diffs: value("theirs"), says: "base.a.1 changes a value of theirs"},
		"an own binding on it": {own: map[string]bool{"theirs": true}, says: "binds the check theirs of its base"},
		"another value":        {diffs: value("max")},
		"a level":              {diffs: []project.BaseDifference{{Rule: "base.a.1", Kind: project.DiffLevel}}},
		"a check of its own":   {own: map[string]bool{"ours": true}},
	} {
		err := taken.untouched(kept, c.diffs, c.own)
		switch {
		case c.says == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), "bind an own check instead")):
			t.Errorf("%s: got %v, want it to say %q", name, err, c.says)
		}
	}
}

// TestACheckOfTheBaseStandsAsTheBaseProvedIt: a binding on a check of the
// base has the cells of the base's release and none of this rulebook's, so
// one the base didn't prove has none. Risk: a cell written here proves code
// that was not run.
func TestACheckOfTheBaseStandsAsTheBaseProvedIt(t *testing.T) {
	t.Parallel()
	theirs := model.Binding{Tool: "lint", Key: "theirs", Checker: "theirs"}
	ours := model.Binding{Tool: "lint", Key: "max"}
	book := model.Book{Rules: []model.Rule{{ID: "base.a.1", Bindings: []model.Binding{theirs, ours}}}}
	cell := func(b model.Binding, version string) model.Cell {
		return model.Cell{Binding: proof.BindingText(b.Ref("base.a.1")), ToolVersion: version}
	}
	own := []model.Cell{cell(theirs, "own"), cell(ours, "own")}
	for name, c := range map[string]struct {
		base []model.Cell
		want []string
	}{
		"proven there":     {base: []model.Cell{cell(theirs, "base"), cell(ours, "base")}, want: []string{"own", "base"}},
		"not proven there": {want: []string{"own"}},
	} {
		taken := takenCode{rows: []model.CheckerRecord{{Name: "theirs"}}, cells: c.base}
		var got []string
		for _, x := range taken.standing(book, own) {
			got = append(got, x.ToolVersion)
		}
		if strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("%s: cells of %q, want %q", name, got, c.want)
		}
	}
}
