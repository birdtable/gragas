package coreapi

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// TestAnExplainedRuleSaysNoLoginInAnyOfItsWords: an explained rule holds no
// login in a word a file gave, at any depth, and says the words beside it. The
// value the rulebook holds stays as it was read, and an answer with no login
// comes back as it is.
//
// Risk: a new member of an explained rule is left out.
func TestAnExplainedRuleSaysNoLoginInAnyOfItsWords(t *testing.T) {
	t.Parallel()
	e := filledWith[model.Explained](loginIn)
	// an id has a form of its own, and a binding's tool is one of the catalog's
	e.Alias = ""
	e.Rules[0].Rule, e.Rules[0].Bindings[0].Tool = "go.errors.3", "golangci-lint"
	value := []any{loginIn, "beside it"}
	e.Rules[0].Bindings[0].Value = value
	got := explainedSaid(e)
	if text := fmt.Sprintf("%+v", got); strings.Contains(text, "zq12pw") || strings.Contains(text, "someone") {
		t.Errorf("the login is said:\n%s", text)
	}
	const kept = "read " + loginNotShown + " now"
	r := got.Rules[0]
	b := r.Bindings[0]
	if b.Value != loginNotShown {
		t.Errorf("a list that holds a login is said %v, want %q", b.Value, loginNotShown)
	}
	for name, said := range map[string]string{
		"what was asked": got.Asked, "the tool": got.Tool, "the entry": got.Entry,
		"the page": r.Page, "the explorer": r.Explorer, "a demote's reason": r.Demoted,
		"what the base says": r.Base[0], "a rule left out": got.LeftOut[0], "the key": b.Key, "the preset": b.Preset, "a version not tested": b.Untested[0], "a version of a cell": b.Cells[0].ToolVersion,
	} {
		if said != kept {
			t.Errorf("%s is said %q, want %q", name, said, kept)
		}
	}
	if !reflect.DeepEqual(value, []any{loginIn, "beside it"}) {
		t.Errorf("the rulebook's value was written over: %v", value)
	}

	for name, value := range map[string]any{
		"a package at its version": "npm:lint-a@1.2.3", "a list": []any{"@scope/lint-a", 3.5, true}, "no value": nil,
		"a mapping": map[string]any{"list-mode": "lax", "of": []any{map[string]any{"depth": 2}}},
	} {
		plain := func() model.Explained {
			e := filledWith[model.Explained]("npm:lint-a@1.2.3")
			e.Rules[0].Bindings[0].Value = value
			return e
		}
		if got := explainedSaid(plain()); !reflect.DeepEqual(got, plain()) {
			t.Errorf("%s: an answer with no login is said\n%+v, want\n%+v", name, got, plain())
		}
	}
}

// TestAMappingIsSaidWithoutTheLoginInIt: a mapping that holds a login, in a key,
// in a value, over the two or in a list, is not shown, one with none is said as
// it stands, and the mapping that was given stays as it was.
//
// Risk: a value of a kind the judge does not read is said whole.
func TestAMappingIsSaidWithoutTheLoginInIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		value func() any
		want  any
	}{
		"in a value":             {func() any { return map[string]any{"list-mode": loginIn} }, loginNotShown},
		"in a key":               {func() any { return map[string]any{loginIn: "lax"} }, loginNotShown},
		"in a list":              {func() any { return []any{map[string]any{"list-mode": loginIn}} }, loginNotShown},
		"deep":                   {func() any { return map[string]any{"a": map[string]any{"b": []any{loginIn}}} }, loginNotShown},
		"over both":              {func() any { return map[string]any{"someone": "zq12pw@host.example"} }, loginNotShown},
		"an address":             {func() any { return map[string]any{"https": "//someone:zq12pw@host.example"} }, loginNotShown},
		"a user":                 {func() any { return map[string]any{"-u": "someone:zq12pw"} }, loginNotShown},
		"a user in the key":      {func() any { return map[string]any{"curl -u someone": "zq12pw"} }, loginNotShown},
		"beside a key":           {func() any { return map[string]any{"x": "token:zq12pw"} }, loginNotShown},
		"after a user":           {func() any { return []any{"-u", "someone:zq12pw"} }, loginNotShown},
		"over a space":           {func() any { return map[string]any{"bob": "my pw@h.test"} }, loginNotShown},
		"an address in brackets": {func() any { return map[string]any{"bob": "my pw@[::1]"} }, loginNotShown},
		"digits, a space":        {func() any { return map[string]any{"https": "//bob:12 x@host.example"} }, loginNotShown},
		"a space, the file":      {func() any { m := ordered.NewMap(1); m.Set("bob", "my pw@h.test", 1); return m }, loginNotShown},
		"digits, the file":       {func() any { m := ordered.NewMap(1); m.Set("https", "//bob:12 x@host.example", 1); return m }, loginNotShown},
		"with none":              {func() any { return map[string]any{"list-mode": "lax", "n": []any{1.5, nil}} }, map[string]any{"list-mode": "lax", "n": []any{1.5, nil}}},
		"in the file":            {func() any { m := ordered.NewMap(1); m.Set("someone", "zq12pw@host.example", 1); return m }, loginNotShown},
	} {
		given := c.value()
		if got := wholeSaid(given, sayNoLogin); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: said %v, want %v", name, got, c.want)
		}
		if !reflect.DeepEqual(given, c.value()) {
			t.Errorf("%s: what was given is now %v", name, given)
		}
	}
}

// TestAPatternIsSaidAsItStands: each of these patterns and names is said under
// its key, as a file's mapping and as a plain one.
//
// Risk: a rule's ordinary options are not shown.
func TestAPatternIsSaidAsItStands(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		key   string
		value any
	}{
		"a pattern":          {"pattern", "@/**"},
		"a list of patterns": {"group", []any{"@app/*", "@lib/*"}},
		"a scoped name":      {"name", "@scope/x"},
		"with a ?":           {"regex", "^(a|b)?$"},
		"with a #":           {"regex", "^#[0-9]+$"},
		"at its version":     {"name", "lint-a@1.2.3"},
		"an @ and a class":   {"regex", "^[\"'](@[^/]+/)?x"},
		"after a word":       {"someone", "zq12pw@1.2.3"},
		"deeper":             {"all", []any{map[string]any{"kind": "string", "regex": "^['\"]?x['\"]?$"}}},
	} {
		inFile := ordered.NewMap(1)
		inFile.Set(c.key, c.value, 1)
		plain := map[string]any{c.key: c.value}
		for _, v := range []any{inFile, plain, []any{"error", inFile}, []any{"error", plain}} {
			if got := wholeSaid(v, sayNoLogin); ordered.Repr(got) != ordered.Repr(v) || got == any(loginNotShown) {
				t.Errorf("%s: %T is said %v, want it as it stands", name, v, got)
			}
		}
		if got := wholeSaid(plain, sayNoLogin); !reflect.DeepEqual(got, plain) {
			t.Errorf("%s: said %v, want %v", name, got, plain)
		}
	}
}
