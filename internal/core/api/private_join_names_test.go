package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: a join writes a later rulebook's term or clashed rule under
// its name, and the private one is then shown with its text.
func TestAJoinHidesAPrivateTermAndClashedRuleUnderTheNamesItWrites(t *testing.T) {
	t.Parallel()
	said := func(name string, private bool) link.NamedBook {
		text := name + " says"
		if private {
			text = marker + " says"
		}
		return link.NamedBook{Name: name, Book: model.Book{
			Identity: model.RulebookIdentity{Name: name, Private: private},
			Terms:    []model.Term{{Slug: "t", Definition: text}},
			Clashed:  []model.Rule{{ID: "a.b.1", Statement: text}},
			Vocabulary: model.Vocabulary{
				Places:     []model.Place{{ID: name, Line: text}},
				Dimensions: []model.Dimension{{ID: name, Description: text}},
				Tags:       []model.VocabularyTag{{ID: name, Dimension: name, Description: text}},
			},
		}}
	}
	for order, books := range map[string][]link.NamedBook{
		"the private one first": {said("own", true), said("open", false)},
		"the private one later": {said("open", false), said("own", true)},
	} {
		whole, _, err := model.JoinWhole([]model.WholeBook{model.Whole(books[0].Book), model.Whole(books[1].Book)}, []string{"", books[1].Name + ":"},
			func([]model.Book) (model.Book, []map[model.RuleID]model.RuleID, error) { return link.JoinNamed(books) })
		if err != nil {
			t.Fatal(err)
		}
		shown := whole.Shown(false)
		text := fmt.Sprintf("%+v %+v %+v", shown.Terms, shown.Clashed, shown.Vocabulary)
		if strings.Contains(text, marker) {
			t.Errorf("%s: shown holds a private text: %s", order, text)
		}
		if strings.Count(text, "open says") != 5 {
			t.Errorf("%s: the public rulebook's texts are not shown: %s", order, text)
		}
	}
}
