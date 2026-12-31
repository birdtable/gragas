package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// codeNames are the names of code, in its order.
func codeNames(code []project.CheckerCode) []string {
	out := make([]string, 0, len(code))
	for _, c := range code {
		out = append(out, c.Name)
	}
	return out
}

// twoPublishers are three checks by two publishers, not in order.
func twoPublishers() []project.CheckerCode {
	return []project.CheckerCode{
		{Name: "no-loops", Publisher: "oak", Digest: "sha256:c"},
		{Name: "links", Publisher: "ash", Digest: "sha256:b", From: "grove"},
		{Name: "budgets", Publisher: "oak", Digest: "sha256:a"},
	}
}

// TestAnswerCodeAsksOfEachPublisherThePinDoesNotName: a check whose publisher
// the pin doesn't name is open until the command names that publisher, and the
// pin then names it; one check by another publisher than before is asked of
// again.
// Risk: a project takes code by a publisher nobody there said yes to.
func TestAnswerCodeAsksOfEachPublisherThePinDoesNotName(t *testing.T) {
	t.Parallel()
	moved := []project.CheckerCode{{Name: "links", Publisher: "oak", Digest: "sha256:b"}}
	for _, c := range []struct {
		name                                  string
		ask                                   project.CodeAsk
		open, taken, unborne, publishersAfter []string
	}{
		{"none recorded, none given", project.CodeAsk{Code: twoPublishers()}, []string{"links", "budgets", "no-loops"}, nil, nil, nil},
		{"one recorded", project.CodeAsk{Recorded: []string{"oak"}, Code: twoPublishers()}, []string{"links"}, nil, nil, []string{"oak"}},
		{"one given", project.CodeAsk{Given: []string{"oak"}, Code: twoPublishers()}, []string{"links"}, []string{"budgets", "no-loops"}, nil, []string{"oak"}},
		{"one recorded, the other given twice", project.CodeAsk{Recorded: []string{"oak"}, Given: []string{"ash", "ash"}, Code: twoPublishers()}, nil, []string{"links"}, nil, []string{"ash", "oak"}},
		{"both recorded", project.CodeAsk{Recorded: []string{"ash", "oak"}, Code: twoPublishers()}, nil, nil, nil, []string{"ash", "oak"}},
		{"a recorded one given again", project.CodeAsk{Recorded: []string{"ash", "oak"}, Given: []string{"oak"}, Code: twoPublishers()}, nil, nil, nil, []string{"ash", "oak"}},
		{"a name no check bears", project.CodeAsk{Recorded: []string{"ash", "oak"}, Given: []string{"elm"}, Code: twoPublishers()}, nil, nil, []string{"elm"}, []string{"ash", "oak"}},
		{"a recorded one with no check stays", project.CodeAsk{Recorded: []string{"elm"}}, nil, nil, nil, []string{"elm"}},
		{"another recorded publisher than before", project.CodeAsk{Recorded: []string{"ash", "oak"}, Was: moved, Code: twoPublishers()}, []string{"links"}, nil, nil, []string{"ash", "oak"}},
		{"another recorded publisher, given", project.CodeAsk{Recorded: []string{"ash", "oak"}, Given: []string{"ash"}, Was: moved, Code: twoPublishers()}, nil, []string{"links"}, nil, []string{"ash", "oak"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := project.AnswerCode(c.ask)
			for _, f := range []struct {
				what      string
				got, want []string
			}{
				{"open", codeNames(got.Open), c.open}, {"taken", codeNames(got.Taken), c.taken},
				{"unborne", got.Unborne, c.unborne}, {"publishers", got.Publishers, c.publishersAfter},
			} {
				if !slices.Equal(f.got, f.want) {
					t.Errorf("AnswerCode: %s = %q, want %q", f.what, f.got, f.want)
				}
			}
		})
	}
}

// TestCodeLinesSayWhoseCheckItIs: a check's line holds its name, its publisher,
// the rulebook it is from, the publisher it was by, and its digest.
// Risk: a person says yes to a check without seeing whose it is.
func TestCodeLinesSayWhoseCheckItIs(t *testing.T) {
	t.Parallel()
	was := []project.CheckerCode{{Name: "budgets", Publisher: "elm"}}
	got := project.CodeLines(twoPublishers(), was, strings.ToUpper)
	want := []string{"NO-LOOPS by OAK, sha256:c", "LINKS by ASH, as GROVE's release says, sha256:b", "BUDGETS by OAK, which was by ELM, sha256:a"}
	if !slices.Equal(got, want) {
		t.Errorf("CodeLines =\n%q\nwant\n%q", got, want)
	}
}

// TestPublisherFlagsAreGivenWholeOrNotAtAll: the flags name every publisher,
// and there are none where one is hidden or isn't a publisher's name.
// Risk: a line to type holds a gap, or a word that is no name.
func TestPublisherFlagsAreGivenWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	same := func(s string) string { return s }
	hidesAsh := func(s string) string { return strings.ReplaceAll(s, "ash", "[hidden]") }
	for _, c := range []struct {
		names []string
		say   func(string) string
		want  string
		whole bool
	}{
		{[]string{"@ash", "oak"}, same, " --publisher @ash --publisher oak", true},
		{[]string{"ash", "oak"}, hidesAsh, "", false},
		{[]string{"oak", "two words"}, same, "", false},
		{nil, same, "", true},
	} {
		if got, whole := project.PublisherFlags(c.names, c.say); got != c.want || whole != c.whole {
			t.Errorf("PublisherFlags(%q) = %q, %v; want %q, %v", c.names, got, whole, c.want, c.whole)
		}
	}
}
