package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseHoldsNoCheckerButTheCheckoutsFiles: each file given for a checker
// stands in checkers/<name>/ at its path with its bytes, and each file of a dist
// there is given. A row from another rulebook is held to none of it: its code is
// that rulebook's. Risk: a release ships code into other repositories that is
// not the code the proof ran.
func TestAReleaseHoldsNoCheckerButTheCheckoutsFiles(t *testing.T) {
	t.Parallel()
	const own = `{"name":"house","publisher":"team"}` + "\n"
	const taken = `{"name":"house","publisher":"team","from":"parent"}` + "\n"
	plain := map[string]string{"a.js": "a", "lib/b.js": "b"}
	packaged := map[string]string{"package.json": "{}", "dist/i.js": "i"}
	for how, c := range map[string]struct {
		row         string
		held, given map[string]string
		says        string // "" for one that holds
	}{
		"no dist":                   {own, map[string]string{"a.js": "a", "lib/b.js": "b", "a.test.js": "t"}, plain, ""},
		"a package and its dist":    {own, map[string]string{"package.json": "{}", "dist/i.js": "i", "src/i.ts": "s"}, packaged, ""},
		"a file the checkout lacks": {own, map[string]string{"a.js": "a"}, plain, "lib/b.js"},
		"another letter case":       {own, map[string]string{"A.js": "a", "lib/b.js": "b"}, plain, "a.js"},
		"another byte":              {own, map[string]string{"a.js": "a", "lib/b.js": "c"}, plain, "lib/b.js"},
		"another byte beside dist":  {own, map[string]string{"package.json": "[]", "dist/i.js": "i"}, packaged, "package.json"},
		"a file of dist not given":  {own, map[string]string{"package.json": "{}", "dist/i.js": "i", "dist/j.js": "j"}, packaged, "dist/j.js"},
		"the first of two":          {own, map[string]string{"a.js": "x", "lib/b.js": "x"}, plain, "a.js"},
		"no folder":                 {own, nil, plain, "no checkers/house"},
		"a row from another":        {taken, nil, plain, ""},
	} {
		w := porttest.NewWorld(t)
		files := map[string]string{"checkers.jsonl": c.row}
		for at, data := range c.held {
			files["checkers/house/"+at] = data
		}
		root := w.Seed("/book", files)
		built := map[string]string{}
		for at, data := range c.given {
			built["house/"+at] = data
		}
		dir := string(w.Seed("/built", built))
		w.Seed(dir+"/house", c.given)
		_, code, err := compiledCheckers(t.Context(), w.Ports(), root, "", checkerDirs{built: dir, analyzers: ""})
		if c.says == "" {
			if err != nil || len(code) != 1 {
				t.Errorf("%s: %+v, %v; want the one checker", how, code, err)
			}
			continue
		}
		refused, ok := errors.AsType[*release.Refusal](err)
		if !ok || !strings.Contains(refused.Msg, "house") || !strings.Contains(refused.Msg, c.says) {
			t.Errorf("%s: %v, want it refused naming house and %q", how, err, c.says)
		}
	}
}

// TestOnlyABindingThatCanPassHoldsItsChecker: with no cell at all, a binding
// that names the checker holds it back, one of a proposed rule too. One at
// severity off, one of a retired rule and one a review judges can never pass, so
// none holds it, and a row from another rulebook is not held. Risk: a checker no
// release can ever ship.
func TestOnlyABindingThatCanPassHoldsItsChecker(t *testing.T) {
	t.Parallel()
	bound := model.Binding{Tool: "lint", Target: model.TargetSource, Key: "k", Severity: model.SeverityError, Checker: "house"}
	off, reviewed := bound, bound
	off.Severity, reviewed.Rung = model.SeverityOff, model.MaxRung
	for how, c := range map[string]struct {
		status  model.Status
		binding model.Binding
		from    string
		held    bool
	}{
		"an active rule's":   {model.Active, bound, "", true},
		"a proposed rule's":  {model.Proposed, bound, "", true},
		"at off":             {model.Active, off, "", false},
		"of a retired rule":  {model.Retired, bound, "", false},
		"a review's":         {model.Active, reviewed, "", false},
		"a row from another": {model.Active, bound, "parent", false},
	} {
		book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Status: c.status, Bindings: []model.Binding{c.binding}}}}
		code := []model.CheckerRecord{{Name: "house", From: c.from}}
		if got := unprovenCheckers(book, nil, proofAge{}, code); c.held != (len(got) == 1) {
			t.Errorf("%s: %+v; want it held: %v", how, got, c.held)
		}
	}
}
