package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheLineForANestedProjectCarriesNoLogin: a query of files that a project
// below this one has names the line to type there, and the help of the command
// in its place where the SELECT or a value holds a login, with a scheme before
// it or with none. An ordinary SELECT keeps its line.
// Risk: the line to paste repeats a login into a log or a chat.
func TestTheLineForANestedProjectCarriesNoLogin(t *testing.T) {
	t.Parallel()
	w, l := nestedProject(t, "format: 1\nparts: [go]\n", map[string]string{"x/.gragas/pin.json": nestedPin})
	named := func(value string) model.QueryAsk {
		return model.QueryAsk{SQL: "SELECT $s", Params: []model.QueryParam{{Name: "s", Value: value}}}
	}
	for name, c := range map[string]struct {
		q    model.QueryAsk
		want string
	}{
		"a login in the SELECT":            {model.QueryAsk{SQL: "SELECT 'https://someone:kumquat@host.example'"}, "gragas query --help"},
		"one with no scheme in the SELECT": {model.QueryAsk{SQL: "SELECT 'someone:kumquat@host.example'"}, "gragas query --help"},
		"one with no scheme in a value":    {named("someone:kumquat@host.example"), "gragas query --help"},
		"a cast and a mail address":        {model.QueryAsk{SQL: "SELECT 1::TEXT, 'a@b.example'"}, "gragas query SELECT 1::TEXT, 'a@b.example' --file ./Taskfile.yml"},
		"a version in a value":             {named("npm:alias@1.2.3"), "gragas query SELECT $s --param s=npm:alias@1.2.3 --file ./Taskfile.yml"},
	} {
		_, _, err := coreapi.OwnFiles(w.Ports(), l, c.q, []string{"x/Taskfile.yml"})
		in, ok := errors.AsType[*project.InNested](err)
		if !ok {
			t.Errorf("%s: %v, want the path named as a nested project's", name, err)
			continue
		}
		if got := strings.Join(in.Line, " "); got != c.want {
			t.Errorf("%s: the line is %q, want %q", name, got, c.want)
		}
		if slices.ContainsFunc(in.Line, func(word string) bool { return strings.Contains(word, "kumquat") }) {
			t.Errorf("%s: the line holds the login", name)
		}
	}
}
