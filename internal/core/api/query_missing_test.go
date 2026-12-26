package coreapi

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAHookGoesOnOnlyWhereNoRulesAreThereYet: of all that Query and
// QueryProject answer, the ends that say no rules are there yet, or that a
// manifest names what its pin does not, inform, each
// also with a listed name hidden in it; a broken file, a refused copy, a store
// that failed and an error of no known kind do not, and neither does a rulebook
// that is not ready in a store that did not close.
// Risk: a pin that no run can read passes in a hook for good, and nobody sees
// it. Planted: every not-ready error informs.
func TestAHookGoesOnOnlyWhereNoRulesAreThereYet(t *testing.T) {
	t.Parallel()
	ready := func(err error) error { return projectNotReady(err) }
	yaml := &queryNotReady{msg: "the rulebook is kept as YAML"}
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"no project":                   {ready(&project.NotReady{Why: "no pin"}), true},
		"a source that is no folder":   {ready(&project.NoSource{}), false},
		"a release not fetched":        {ready(&project.NotReady{Why: "not fetched", Err: port.ErrNotFetched}), true},
		"a release not held":           {&ParentError{Msg: "not fetched", Err: port.ErrNotFetched}, true},
		"rules that are no tables":     {yaml, true},
		"no rulebook":                  {ErrNoBook, true},
		"no git to read with":          {ready(&project.NotReady{Why: "no git", Err: port.ErrUnavailable}), false},
		"a pin that is broken":         {ready(&project.PinError{}), false},
		"a pin of a newer format":      {ready(&project.PinNotReady{}), false},
		"a lock of a newer format":     {ready(&project.NewerFile{}), false},
		"a manifest past its pin":      {ready(&project.Widened{}), true},
		"a manifest that is broken":    {ready(&project.FileError{}), false},
		"a copy that changed":          {ready(&project.CopyRefused{}), false},
		"a release that is refused":    {&ParentError{Msg: "changed", Err: &release.Refused{Cause: release.FileChanged}}, false},
		"a rulebook the store refuses": {storeNotReady(port.ErrRulebookRefused), false},
		"two rulebooks":                {ErrTwoBooks, false},
		"a query the store refuses":    {&model.QueryRefused{Msg: "no"}, false},
		"an open run":                  {&OpenRecordError{}, false},
		"a store that did not close":   {errors.Join(yaml, errNotClosed), false},
		"not ready with no cause":      {ErrNotReady, false},
		"a failure of no kind":         {errors.New("read"), false},
	} {
		if got := QueryInforms(c.err); got != c.want {
			t.Errorf("%s: a hook goes on: %t, want %t", name, got, c.want)
		}
		if got := QueryInforms(&maskedError{err: c.err, text: "of <name>"}); got != c.want {
			t.Errorf("%s, with a name hidden: a hook goes on: %t, want %t", name, got, c.want)
		}
	}
}

// emptied is a store whose rulebook answers every query with err, and keeps the
// tables it was loaded with.
type emptied struct {
	port.Store
	loaded, err error
	closed      error
	tables      *[]string
}

func (s emptied) Load(_ context.Context, tables []contract.Table, _ []port.TableCheck, _ []port.Definition, _ []model.StoreFile) (port.Rulebook, error) {
	for _, t := range tables {
		*s.tables = append(*s.tables, t.Name)
	}
	return emptyBook{heldRows{err: s.err}, s.closed}, s.loaded
}

type emptyBook struct {
	heldRows
	closed error
}

func (b emptyBook) Close() error { return b.closed }

// TestAQueryStoppedWithoutTheTagsCountsAsReadingThem: a query is run in a store
// with no tags of packages and files; one that runs there reads none, and one
// that is stopped, by its time as by a name that is not there, counts as reading
// them. A store that does not load or close is the run's failure.
// Risk: a query that is slow where it is asked passes as one about no package,
// and a package of no kind is told that no rule holds it. Planted: a query past
// its time counts as reading none.
func TestAQueryStoppedWithoutTheTagsCountsAsReadingThem(t *testing.T) {
	t.Parallel()
	failed := errors.New("disk")
	for name, c := range map[string]struct {
		s     emptied
		reads bool
		err   error
	}{
		"it runs":                  {emptied{}, false, nil},
		"a name is not there":      {emptied{err: &model.QueryStopped{Why: "no such table"}}, true, nil},
		"past its time":            {emptied{err: context.DeadlineExceeded}, true, nil},
		"not one SELECT":           {emptied{err: port.ErrNotSelect}, true, nil},
		"the store does not load":  {emptied{loaded: failed}, true, failed},
		"the store does not close": {emptied{closed: failed}, true, failed},
	} {
		var tables []string
		c.s.tables = &tables
		reads, err := readsTags(t.Context(), c.s, model.QueryAsk{SQL: "SELECT 1"}, nil)
		if reads != c.reads || !errors.Is(err, c.err) {
			t.Errorf("%s: reads the tags: %t, %v, want %t, %v", name, reads, err, c.reads, c.err)
		}
		if slices.Contains(tables, "package_tags") || slices.Contains(tables, "file_tags") || !slices.Contains(tables, "packages") || !slices.Contains(tables, "rules") {
			t.Errorf("%s: the store has the tables %q, want the rulebook's and the project's but the tags", name, tables)
		}
	}
}

// TestAnUndeclaredTagIsSaidInWords: the refusal and the line beside an answer
// name the dimension, its tags and the file that takes one; a dimension no pin
// takes a tag of says so. A dimension that warns never refuses, and one that
// refuses is in no line beside rows.
// Risk: a person is told to declare a tag where none is taken.
func TestAnUndeclaredTagIsSaidInWords(t *testing.T) {
	t.Parallel()
	kind := model.Undeclared{Dimension: "kind", Tags: []string{"kind:cli", "kind:library"}, DeclaredIn: ".gragas/pin.json"}
	language := model.Undeclared{Dimension: "language", Tags: []string{"language:go"}}
	warns := func(u model.Undeclared) model.Undeclared { u.Warns = true; return u }
	const kinds = "this project declares no kind (kind:cli, kind:library): add one to tags in .gragas/pin.json"
	const languages = "this project declares no language (language:go), and a pin takes no tag of it, so the rulebook has to ask for none"
	for name, c := range map[string]struct {
		a       model.QueryAnswer
		refusal string
		notes   []string
	}{
		"nothing open":      {model.QueryAnswer{}, "", nil},
		"both refuse":       {model.QueryAnswer{Undeclared: []model.Undeclared{kind, language}}, "which rules apply is not known: " + kinds + "; " + languages, nil},
		"one of two warns":  {model.QueryAnswer{Undeclared: []model.Undeclared{warns(kind), language}}, "which rules apply is not known: " + languages, nil},
		"rules not decided": {model.QueryAnswer{Undecided: 1, Undeclared: []model.Undeclared{warns(kind), warns(language)}}, "", []string{"1 rule could not be decided: " + kinds + "; " + languages}},
		"all decided":       {model.QueryAnswer{Undeclared: []model.Undeclared{warns(kind)}}, "", nil},
		"another warns":     {model.QueryAnswer{Undeclared: []model.Undeclared{warns(kind), warns(language)}}, "", []string{languages}},
	} {
		if got := undeclaredRefusal(c.a.Undeclared); got != c.refusal {
			t.Errorf("%s: the refusal is %q, want %q", name, got, c.refusal)
		}
		if got := QueryNotes(c.a); !slices.Equal(got, c.notes) {
			t.Errorf("%s: the lines are %q, want %q", name, got, c.notes)
		}
	}
}
