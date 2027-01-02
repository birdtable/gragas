package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// needing is a plugin whose manifest needs what needs names.
type needing struct {
	port.Plugin

	needs []string
	tool  string
}

func (n needing) Manifest() plugin.Tool { return plugin.Tool{Tool: n.tool, Needs: n.needs} }

// TestOnlyTheRulebooksOwnListedCheckerIsTold: Risk: a plugin's refusal of an
// entry that names no checker code is skipped by naming code that is not the
// rulebook's, or one a plugin does not take.
func TestOnlyTheRulebooksOwnListedCheckerIsTold(t *testing.T) {
	t.Parallel()
	takes := []string{plugin.FeatureEntryChecker}
	own := []model.Checker{{Name: "wrap-plugin"}}
	for _, c := range []struct {
		name, rulebook, checker string
		needs                   []string
		listed                  []model.Checker
		told                    bool
	}{
		{name: "its own", rulebook: "team-book", checker: "wrap-plugin", needs: takes, listed: own, told: true},
		{name: "another rulebook's", rulebook: "team-book", checker: "wrap-plugin", needs: takes, listed: []model.Checker{{Name: "wrap-plugin", From: "base-book"}}},
		{name: "not in the list", rulebook: "team-book", checker: "other-plugin", needs: takes, listed: own},
		{name: "a binding that names none", rulebook: "team-book", needs: takes, listed: own},
		{name: "a plugin that takes none", rulebook: "team-book", checker: "wrap-plugin", listed: own},
		{name: "a name that is no package's", rulebook: "Team Book", checker: "wrap-plugin", needs: takes, listed: own},
	} {
		book := model.Book{Identity: model.RulebookIdentity{Name: c.rulebook}, Rules: []model.Rule{{ID: "a.b.1",
			Bindings: []model.Binding{{Tool: "eslint", Key: "wrap", Checker: c.checker}}}}}
		got := toldOwn(map[string]port.Plugin{"eslint": needing{needs: c.needs}}, book, c.listed)
		if _, told := got["eslint"].(toldChecker); told != c.told {
			t.Errorf("%s: told %t, want %t", c.name, told, c.told)
		}
	}
}

// TestACheckTakenFromABaseIsNotNamedToAPlugin: Risk: a project's build names
// the code of a base's check as the rulebook's own, which its release did not.
func TestACheckTakenFromABaseIsNotNamedToAPlugin(t *testing.T) {
	t.Parallel()
	book := model.Book{Identity: model.RulebookIdentity{Name: "team-book"}, Rules: []model.Rule{{ID: "a.b.1", Bindings: []model.Binding{
		{Tool: "eslint", Target: "source", Key: "wrap", Checker: "wrap-plugin"},
		{Tool: "eslint", Target: "source", Key: "based", Checker: "base-plugin", Taken: true},
	}}}}
	got := toldBound(needing{tool: "eslint", needs: []string{plugin.FeatureEntryChecker}}, book)
	told, ok := got.(toldChecker)
	if !ok || len(told.at) != 1 || told.at[[2]string{"wrap", "source"}] != "wrap-plugin" {
		t.Errorf("the plugin is %#v, want it told of wrap-plugin alone", got)
	}
}

// TestAPluginToldOfACheckerKeepsItsNamesHidden: what is judged after its call
// is masked as it was before it was told.
func TestAPluginToldOfACheckerKeepsItsNamesHidden(t *testing.T) {
	t.Parallel()
	list, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	masked := maskedPlugin{needing{}, list}
	for name, p := range map[string]port.Plugin{
		// as a check holds it: wrapped as it is opened, then told
		"a run's nesting": toldChecker{Plugin: firstCall{Plugin: masked}},
		"the other one":   firstCall{Plugin: toldChecker{Plugin: masked}},
	} {
		said := maskedFrom(p, &plugin.AnswerError{Why: "holds zorbquux"})
		if answer, ok := errors.AsType[*plugin.AnswerError](said); !ok || strings.Contains(answer.Why, "zorbquux") {
			t.Errorf("%s: said %q, want the name hidden", name, said)
		}
	}
}
