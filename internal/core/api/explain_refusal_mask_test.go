package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// pinNaming is the pin of an explainWorld with its source and its parts as
// given.
func pinNaming(t *testing.T, source string, parts ...string) map[string]string {
	t.Helper()
	pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: source, Version: "0.9.0", ContentHash: porttest.TreeSum(explainWorld(t, nil).release), Tags: model.DeclaredTags(parts, []string{"service"}), Format: 1})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{".gragas/pin.json": string(pin)}
}

// refusedWorld is an explainWorld with extra in its project and a names list that
// holds the made-up name by its hash, its release fetched where its pin lets it.
func refusedWorld(t *testing.T, extra map[string]string) *explained {
	t.Helper()
	e := explainWorld(t, extra)
	e.SeedRelease("https://git.example/"+madeUpName, "v0.1.0", e.release) // a source with no tag the pin names
	_, _ = e.explain(t, "", untooled)                                     // a pin that is refused is what some rows are of
	e.SeedOutside("/names", madeUpHash())
	e.ask.NamesFile = "/names"
	return e
}

// TestExplainRefusesWithoutAListedName: what explain in a project refuses, it
// says without the listed name that was typed or that a file of the project
// holds, and the rest of its sentence stands.
//
// Risk: a private name is printed by the run that ends on it. Planted:
// ExplainProject hands its error on as it is.
func TestExplainRefusesWithoutAListedName(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		extra   map[string]string
		asked   []string
		want    string
		unknown bool // an UnknownRule, else not ready
	}{
		"a typed path outside the project": {asked: []string{"../" + madeUpName}, want: "no rule has the id or alias " + format.MaskedName, unknown: true},
		"three typed words":                {asked: []string{"a", madeUpName, "b"}, want: "no rule has the id or alias " + format.MaskedName, unknown: true},
		"a typed address":                  {asked: []string{madeUpName + "=https://u:p@git.example/x"}, want: "no rule has the id or alias " + format.MaskedName, unknown: true},
		"a pin's part":                     {extra: pinNaming(t, explainSource, "go", madeUpName), asked: []string{"a.go"}, want: format.MaskedName},
		"a pin's member":                   {extra: map[string]string{".gragas/pin.json": `{"\n` + madeUpName + `":1,"format":1}` + "\n"}, asked: []string{"a.go"}, want: ".gragas/pin.json:1: "},
		"a source without the release":     {extra: pinNaming(t, "https://git.example/"+madeUpName, "go"), asked: []string{untooled}, want: format.MaskedName},
		"the folder of a refused manifest": {extra: map[string]string{madeUpName + "/.gragas/manifest.json": "nope\n"}, asked: []string{madeUpName + "/a.go"}, want: format.MaskedName},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := refusedWorld(t, c.extra).explain(t, "", c.asked...)
			if err == nil {
				t.Fatal("explain answers, want a refusal")
			}
			said := err.Error()
			unknown, typed := errors.AsType[*coreapi.UnknownRule](err)
			if typed {
				said += "\n" + unknown.Asked
			}
			if strings.Contains(said, madeUpName) || !strings.Contains(said, c.want) {
				t.Errorf("said %q, want %q and no listed name", said, c.want)
			}
			if typed != c.unknown {
				t.Errorf("err = %v, an UnknownRule: %v, want %v", err, typed, c.unknown)
			}
		})
	}
}

// TestToolsOfAProjectRefusesWithoutAListedName: as of explain, for tools.
//
// Risk: as of explain. Planted: ToolsProject hands its error on as it is.
func TestToolsOfAProjectRefusesWithoutAListedName(t *testing.T) {
	t.Parallel()
	_, err := refusedWorld(t, pinNaming(t, explainSource, "go", madeUpName)).tools(t)
	if !errors.Is(err, coreapi.ErrNotReady) || strings.Contains(err.Error(), madeUpName) || !strings.Contains(err.Error(), format.MaskedName) {
		t.Errorf("err = %v, want not ready with the name hidden", err)
	}
}

// TestARefusalOfExplainIsAsReadWithNoListedNameInIt: a list that names nothing
// in it leaves a refusal's text as it is with no list, a typed address left out
// of both; and with a list that cannot be read a typed word is not said again.
//
// Risk: the mask changes a sentence it has nothing to hide in, or a word is
// said before the list is read. Planted: a refusal of several said by its
// members alone; the typed words judged before the list.
func TestARefusalOfExplainIsAsReadWithNoListedNameInIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		extra map[string]string
		asked string
	}{
		"a typed path outside the project": {asked: "../" + madeUpName},
		"a typed address":                  {asked: madeUpName + "=https://u:p@git.example/x"},
		"a pin's part":                     {extra: pinNaming(t, explainSource, "go", madeUpName), asked: "a.go"},
		"a source without the release":     {extra: pinNaming(t, "https://git.example/"+madeUpName, "go"), asked: untooled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			said := func(list string) string {
				e := refusedWorld(t, c.extra)
				e.SeedOutside("/names", list)
				if list == "" {
					e.ask.NamesFile = ""
				}
				_, err := e.explain(t, "", c.asked)
				if err == nil {
					t.Fatal("explain answers, want a refusal")
				}
				return err.Error()
			}
			none := said("")
			if other := said("quuxzorb\n"); other != none || !strings.Contains(none, madeUpName) {
				t.Errorf("with a list that names nothing here %q, with none %q, want the same with its words", other, none)
			}
			if unread := said("re:(\n"); strings.Contains(unread, madeUpName) {
				t.Errorf("with a list that cannot be read, said %q", unread)
			}
		})
	}
}
