package coreapi

import (
	"testing"

	"github.com/birdtable/go-console/shell"

	"github.com/birdtable/gragas/internal/model"
)

// TestADemotesReasonIsReadInEitherSpellingOfTheFlag: the reason of the last
// demote of a rule is the word after --reason, as the CLI records it, or the
// text after --reason= in a line written by hand; another rule's demote, a
// line with no reason and one the splitter refuses give none. Planted failure:
// a reader that takes the first demote, or only one spelling.
func TestADemotesReasonIsReadInEitherSpellingOfTheFlag(t *testing.T) {
	t.Parallel()
	words := func(line string) ([]string, error) { return shell.Split(shell.POSIX, line) }
	line := func(id, command string) model.HistoryEntry {
		return model.HistoryEntry{Kind: "demote", Entity: "rule:" + id, Command: command}
	}
	for _, c := range []struct {
		name    string
		history []model.HistoryEntry
		want    string
	}{
		{"recorded", []model.HistoryEntry{line("go.errors.2", "gragas rule demote go.errors.2 --reason 'its source is private'")}, "its source is private"},
		{"by hand", []model.HistoryEntry{line("go.errors.2", "gragas rule demote go.errors.2 --reason=private")}, "private"},
		{"by hand, quoted", []model.HistoryEntry{line("go.errors.2", "gragas rule demote go.errors.2 '--reason=its source is private'")}, "its source is private"},
		{"the last", []model.HistoryEntry{line("go.errors.2", "gragas rule demote go.errors.2 --reason first"), line("go.errors.2", "gragas rule demote go.errors.2 --reason second")}, "second"},
		{"another rule", []model.HistoryEntry{line("go.errors.3", "gragas rule demote go.errors.3 --reason other")}, ""},
		{"no reason", []model.HistoryEntry{line("go.errors.2", "gragas rule demote go.errors.2")}, ""},
		{"unsplittable", []model.HistoryEntry{line("go.errors.2", "gragas rule demote go.errors.2 --reason 'open")}, ""},
	} {
		if got := demotedFor(c.history, "go.errors.2", words); got != c.want {
			t.Errorf("%s: the reason is %q, want %q", c.name, got, c.want)
		}
	}
}
