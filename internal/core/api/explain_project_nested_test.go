package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// Planted failure: explain answers a path of a nested project from the outer
// pin, or names no folder or command to get its answer by.
func TestExplainSendsAPathOfANestedProjectToIt(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{
		".gragas/pin.json": nestedPin, "x/.gragas/pin.json": nestedPin, "x/a/y.go": "package a\n",
	})
	for _, tc := range []struct{ says, here, asked, folder, typed string }{
		{"a file", "", "x/a/y.go", "x", "gragas explain ./a/y.go"},
		{"a file not there yet", "", "x/a/new.go", "x", "gragas explain ./a/new.go"},
		{"a folder", "", "x/a/", "x", "gragas explain ./a/"},
		{"the project's folder", "", "x", "x", "gragas explain ."},
		{"asked from another folder", "other", "../x/a/y.go", "x", "gragas explain ./a/y.go"},
		{"a name like a flag", "", "x/--json", "x", "gragas explain ./--json"},
		{"a name like a rule id", "", "x/GO-1", "x", "gragas explain ./GO-1"},
	} {
		_, _, err := coreapi.RowsAt(w.Ports(), root, tc.here, []string{"go"}, nil, tc.asked)
		if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "in "+tc.folder+", a project of its own") {
			t.Errorf("%q: err = %v, want not ready naming %s", tc.asked, err, tc.folder)
			continue
		}
		var words []string
		coreapi.ProjectNext(err, "gragas check", func(argv []string) (string, error) { words = argv; return "", nil })
		if !slices.Equal(words, strings.Fields(tc.typed)) {
			t.Errorf("%q: the line is %q, want %q", tc.asked, words, tc.typed)
		}
	}
}

// Planted failure: a folder whose pin makes no project is sent away, or is
// answered with nothing said of its pin.
func TestExplainAnswersAFolderWhosePinIsNoPinAndSaysWhy(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{".gragas/pin.json": nestedPin, "x/.gragas/pin.json": "nope\n", "x/y.go": "package x\n", "z.go": "package z\n"})
	for asked, why := range map[string]string{"x/y.go": "x/.gragas/pin.json", "z.go": ""} {
		got, err := coreapi.NoProjectAt(w.Ports(), root, asked)
		if err != nil || !strings.Contains(got, why) || (why == "") != (got == "") || strings.Contains(got, "\n") {
			t.Errorf("%q: said %q, err %v; want one line naming %q", asked, got, err, why)
		}
	}
}

// Planted failure: a path through a link is said to have a pin that is not there.
func TestExplainSaysNothingOfAPinThatIsNotThere(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{".gragas/pin.json": nestedPin, "plain/b.go": "package plain\n"})
	w.Link(root, "toplain", "plain")
	for _, asked := range []string{"toplain/b.go", "toplain/new.go"} {
		if got, err := coreapi.NoProjectAt(w.Ports(), root, asked); err != nil || got != "" {
			t.Errorf("%q: said %q, err %v; want nothing", asked, got, err)
		}
	}
}

// Planted failure: a listed name that was typed is printed back, in the path
// or in the line.
func TestExplainOfANestedProjectHidesAListedName(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", "zorbquux\n")
	root := w.Seed("/repo", map[string]string{".gragas/pin.json": nestedPin, "x/.gragas/pin.json": nestedPin, "zorbquux/.gragas/pin.json": nestedPin})
	for asked, typed := range map[string]string{
		"x/zorbquux.go": "gragas explain --help",
		"zorbquux/a.go": "gragas explain ./a.go",
		"x/a.go":        "gragas explain ./a.go",
	} {
		err := coreapi.NestedNamedAt(w.Ports(), root, "/names", asked)
		var words []string
		said := coreapi.ProjectNext(err, "gragas check", func(argv []string) (string, error) { words = argv; return strings.Join(argv, " "), nil })
		if err == nil || said != typed || strings.Contains(err.Error()+strings.Join(words, " "), "zorbquux") {
			t.Errorf("%q: line %q, err %v; want %q with the name hidden", asked, said, err, typed)
		}
	}
	w.SeedOutside("/names", "^zorbquux$\n")
	for asked, says := range map[string]string{"x/zorbquux/b/a.go": "x/<name>/b/a.go", "zorbquux/a.go": "<name>/a.go"} {
		if err := coreapi.NestedNamedAt(w.Ports(), root, "/names", asked); err == nil || strings.Contains(err.Error(), "zorbquux") || !strings.Contains(err.Error(), says) {
			t.Errorf("under an anchored line %q is said as %v, want %s in it", asked, err, says)
		}
	}
}
