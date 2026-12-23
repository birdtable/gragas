package root

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// masked is e with every login and every listed name hidden in what it says. It
// works on the words as they are made, since Reason takes an inner error out of
// a masked one. A list that cannot be read is said alone, and, once a write may have
// begun, with that the change may have been made. Where the settings did not
// take the list's path there is no list, and their refusal of it, which names
// the variable and holds no part of the path, is what is said.
func (s *session) masked(e ending) ending {
	s.unhidden()
	mask, err := coreapi.MaskEnding(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		switch refusal := config.NamesPathRefusal(s.p.Config.NamesFile); refusal {
		case "":
			what := err.Error()
			if s.applied && !s.unwritten && !s.json {
				what += "; the change may have been made: the run's record says what was"
			}
			return ending{word: e.word, what: what}
		case e.what:
			return e
		default:
			return ending{word: e.word, what: refusal}
		}
	}
	e.what, e.said = mask(e.what), mask(e.said)
	steps := slices.Clone(e.steps)
	for i, step := range steps {
		steps[i] = mask(step)
	}
	switch {
	case mask(e.next) == e.next && slices.Equal(steps, e.steps):
	case e.prose:
		e.next, e.steps = mask(e.next), steps
	default:
		e = s.withoutNext(e)
	}
	return e
}

// hiddenNext is what an ending says where its next line holds a listed name:
// with <name> in it no shell would run it as meant.
const hiddenNext = "; the line to type holds a listed name, so it is not given (it comes whole when the command runs without that list)"

// hiddenLogin is hiddenNext for a line that holds a login, which no list hides.
const hiddenLogin = "; the line to type holds a login, so it is not given"

// withoutNext is e with the running command's help where its line to type
// stood, and a sentence that says why. A line that holds a login and a listed
// name is said to hold the login, since it comes whole under no list.
func (s *session) withoutNext(e ending) ending {
	why := hiddenNext
	noLogin, err := coreapi.MaskEnding(s.p.World.Owned, "")
	if err != nil || slices.ContainsFunc(e.lines(), func(line string) bool { return noLogin(line) != line }) {
		why = hiddenLogin
	}
	e.what = strings.TrimPrefix(e.what+why, "; ")
	e.next, e.steps = "gragas --help", nil
	if s.running != nil {
		e.next = s.running.CommandPath() + " --help"
	}
	return e
}

// apart is e with each word it says asked for on its own, so a login or a listed
// name in it takes no more than itself. A line to type with one gives way to the
// command's help; advice keeps its words, that one hidden. Under a list that
// cannot be read it is e, and masked says that alone.
func (s *session) apart(e ending) ending {
	say, err := coreapi.MaskSentences(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		return e
	}
	next, steps := say(e.next), slices.Clone(e.steps)
	for i, step := range steps {
		steps[i] = say(step)
	}
	e.what = say(e.what)
	if !e.prose && (next != e.next || !slices.Equal(steps, e.steps)) {
		return s.withoutNext(e)
	}
	e.next, e.steps = next, steps
	return e
}

// sayFault says why a run failed, each word of each line asked for on its own.
// Under a list that cannot be read it says that alone, as an ending does.
func (s *session) sayFault(err error) {
	say, unread := coreapi.MaskSentences(s.p.World.Owned, s.p.Config.NamesFile)
	if unread != nil {
		s.diag("error: ", unread.Error())
		return
	}
	lines := errorLines(err)
	for i, line := range lines {
		lines[i] = say(line)
	}
	s.diag("error: ", lines...)
}

// hides is whether the run's names list hides a part of line, the line to type
// that is made of argv. A list that cannot be read hides it, and unread says why.
func (s *session) hides(argv []string, line string) (hidden bool, unread string) {
	hidden, err := coreapi.HidesLine(s.p.World.Owned, s.p.Config.NamesFile, argv, line)
	if err != nil {
		return true, coreapi.Reason(err)
	}
	return hidden, ""
}
