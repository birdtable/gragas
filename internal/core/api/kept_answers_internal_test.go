package coreapi

import "testing"

// TestAnAnswerNamingAFolderOfTheRunIsNotKept: a folder a read made is new for
// each run, so an answer that names it, or the one lent to the call, would say
// another run's path. One that cannot be read is held to name one.
func TestAnAnswerNamingAFolderOfTheRunIsNotKept(t *testing.T) {
	t.Parallel()
	reads := &Reads{answers: &answers{}}
	madeIn(oncePlugin{answers: reads.answers}, "/made/one")
	s := &keptAnswers{reads: reads}
	for answer, want := range map[string]bool{
		`{"ok":{"at":"/made/one/out"}}`:    true,
		`{"ok":{"at":"\/made\/one\/out"}}`: true,
		`{"ok":{"at":"/lent/two/out"}}`:    true,
		`{"ok":{"at":"src/out"}}`:          false,
		`not an answer`:                    true,
	} {
		if got := s.namesAFolder([]byte(answer), "/lent/two"); got != want {
			t.Errorf("%s: names a folder of the run: %v, want %v", answer, got, want)
		}
	}
}
