package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// serverTo7 is a line of the pin's change on the key that the react and server
// rules state apart, for the side of the server rule.
const serverTo7 = `{"rule":"server.a.1","tool":"lint-a","key":"max","value":7,"reason":"r"}`

// TestCheckHoldsAKeyStatedApartAgainstTheValueThePinsChangeGives: the value of
// a line is built for each side of a key that rules state apart, and a config
// is held to it on the side its folder follows.
// Planted failure: the value is built with no side chosen, so the key is left
// out of what is wanted and the must rule is not judged.
func TestCheckHoldsAKeyStatedApartAgainstTheValueThePinsChangeGives(t *testing.T) {
	t.Parallel()
	react := strings.Replace(serverTo7, "server.a.1", "react.a.1", 1)
	react = strings.Replace(react, `"value":7`, `"value":1`, 1)
	for name, c := range map[string]struct {
		parts, change, config string
		findings              int
		word                  model.Word
	}{
		"one side, the line's value":    {`"part:server"`, serverTo7, "max 7\n", 0, model.Done},
		"one side, the release's value": {`"part:server"`, serverTo7, "max 5\n", 1, model.Findings},
		"the other, the line's value":   {`"part:react"`, react, "max 1\n", 0, model.Done},
		"the other, a weaker value":     {`"part:react"`, react, "max 3\n", 1, model.Findings},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ports, root, ask := apartWorld(t, apartProject{c.parts, c.config, false, model.Active, false, false}, c.change, "")
			got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			var found []string
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "max") {
					found = append(found, f.Msg)
				}
			}
			if len(found) != c.findings || got.Word() != c.word {
				t.Errorf("the check ends %q with %q, want %q and %d findings\n%s", got.Word(), found, c.word, c.findings, placeRows(got))
			}
		})
	}
}

// TestCheckLeavesAConfigUncomparedWhereThePinsValueIsNotBuilt: a build that
// doesn't give the changed key back leaves the config not compared, with why.
// Planted failure: the key is taken out of what is wanted, and nothing is said.
func TestCheckLeavesAConfigUncomparedWhereThePinsValueIsNotBuilt(t *testing.T) {
	t.Parallel()
	ports, root, ask := apartWorld(t, apartProject{`"part:server"`, "max 7\n", false, model.Active, false, false}, serverTo7, "7")
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	const want = "the pin's value for max could not be built"
	if got.Word() == model.Done || !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, want) }) {
		t.Errorf("the check ends %q with rows %+v, want %q", got.Word(), got.NotChecked, want)
	}
}

// TestExplainNamesTheValueOfALineOnAKeyStatedApart: explain of the rule of the
// line says its value, and of the config that holds it that it is as set, as
// check says.
// Planted failure: explain reads the release's side with no side of the key, so
// it has no such word of the entry.
func TestExplainNamesTheValueOfALineOnAKeyStatedApart(t *testing.T) {
	t.Parallel()
	ports, root, ask := apartWorld(t, apartProject{`"part:server"`, "max 7\n", false, model.Active, false, false}, serverTo7, "")
	got, err := coreapi.ExplainProject(t.Context(), ports, string(root), pinFile, []string{"server.a.1"}, ask)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Observations, func(o model.ObservedEntry) bool { return o.Key == "max" && o.Word == model.ObservedAsSet }) {
		t.Errorf("explain says of max %+v, want it as set", got.Observations)
	}
	if !slices.ContainsFunc(got.Changes, func(s string) bool { return strings.Contains(s, "7") }) {
		t.Errorf("explain says of the line %q, want its value 7", got.Changes)
	}
}
