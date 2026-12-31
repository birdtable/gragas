package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleOfSeveralRulebooksHasOneWrittenForm: another way to write a rule is
// answered with the one the project writes, and a rule of one book, or no rule,
// with none. Risk: a line that names a rule another way is read as one that
// names none, with nothing to say what to write.
func TestARuleOfSeveralRulebooksHasOneWrittenForm(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "go.errors.1", Books: []string{"demo", "second", "a:b"}},
		{ID: "a:b:go.errors.8", Books: []string{"a:b"}},
		{ID: "second:go.errors.7", Books: []string{"second"}},
		{ID: "third:go.errors.7", Books: []string{"third"}},
	}
	for name, want := range map[string]string{
		"go.errors.1": "", "second:go.errors.7": "", "go.errors.9": "", "demo:go.errors.7": "",
		"demo:go.errors.1": "go.errors.1", "second:go.errors.1": "go.errors.1",
		"go.errors.7": "second:go.errors.7 or third:go.errors.7",
		// a rulebook's name may hold a ":"
		"go.errors.8": "a:b:go.errors.8", "a:b:go.errors.1": "go.errors.1",
	} {
		if got := project.OtherForm(rules, name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got := project.OtherForm([]model.Rule{{ID: "go.errors.1"}}, "demo:go.errors.1"); got != "" {
		t.Errorf("one book: %q", got)
	}
}
