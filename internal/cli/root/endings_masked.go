package root

import (
	"slices"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// masked is e with every listed name hidden in what it says. It works on the
// words as they are made, since Reason takes an inner error out of a masked
// one. A list that cannot be read is said alone. Where the settings did not
// take the list's path there is no list, and their refusal of it, which names
// the variable and holds no part of the path, is what is said.
func (s *session) masked(e ending) ending {
	mask, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		switch refusal := config.NamesPathRefusal(s.p.Config.NamesFile); refusal {
		case "":
			return ending{word: e.word, what: err.Error()}
		case e.what:
			return e
		default:
			return ending{word: e.word, what: refusal}
		}
	}
	e.what, e.next, e.said = mask(e.what), mask(e.next), mask(e.said)
	e.steps = slices.Clone(e.steps)
	for i, step := range e.steps {
		e.steps[i] = mask(step)
	}
	return e
}
