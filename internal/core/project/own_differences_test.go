package project

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestOwnLinesThatGiveARuleSomethingElseAreItsDifferences: a weaker, another
// and an unranked line are each the project's own line, once a file, by the
// word that says most; a line that adds, repeats or covers is none. Risk: the
// list leaves out a setting by which a project stands apart from its rulebook.
func TestOwnLinesThatGiveARuleSomethingElseAreItsDifferences(t *testing.T) {
	t.Parallel()
	line := func(file, rule string, at int, word model.OwnWord) model.OwnEntry {
		return model.OwnEntry{File: file, Line: at, Key: rule, Word: word}
	}
	got := OwnDifferences([]model.OwnEntry{
		line("a.yml", "go.errors.1", 3, model.OwnDiffers),
		line("a.yml", "go.errors.1", 5, model.OwnWeaker),
		line("a.yml", "go.errors.1", 7, model.OwnUnjudged),
		line("b.yml", "go.errors.1", 2, model.OwnDiffers),
		line("a.yml", "go.errors.2", 9, model.OwnUnjudged),
		line("a.yml", "go.errors.3", 11, model.OwnCovered),
		line("a.yml", "go.errors.3", 12, model.OwnTwice),
		line("a.yml", "go.errors.3", 13, model.OwnAdded),
	}, func(s string) string { return s })
	own := func(file string, at int, word model.OwnWord) model.RuleDifference {
		return model.RuleDifference{Kind: model.DiffOwnLine, Path: file, Word: word, Line: at}
	}
	want := map[model.RuleID][]model.RuleDifference{
		"go.errors.1": {own("a.yml", 5, model.OwnWeaker), own("b.yml", 2, model.OwnDiffers)},
		"go.errors.2": {own("a.yml", 9, model.OwnUnjudged)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
