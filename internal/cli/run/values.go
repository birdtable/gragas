package run

// The question about a value or words the rulebook moved under a line of
// change, asked once, before the plan (spec S71). Unanswered it stays open.

import (
	"context"
	"errors"
	"io"
	"strings"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// A Valuer is a Changer whose plan leaves values open that a person may answer.
type Valuer interface {
	// OpenValues are the values the plan made last leaves open to ask.
	OpenValues() []string
	// AnswerValue answers the one at place row: coreapi.ValueKeep or
	// coreapi.ValueFollow.
	AnswerValue(row int, answer string)
}

const keepValueOrFollow = "keep yours, or follow the rulebook? (keep or follow; enter leaves it open) "

// askValues asks about each open value of p's plan, and says whether one was
// answered, so the plan is another. ok is false where the run ended, with code.
// The end of the input ends the questions and decides nothing further.
func askValues(ctx context.Context, h Host, p Plan, made model.Plan) (answered, ok bool, code int) {
	valuer, asks := p.Change.(Valuer)
	if !asks {
		return false, true, 0
	}
	// a plan that shows a hidden line, or takes no yes, asks about none
	if _, hidden := p.planBlocks(made); p.unaskable(hidden) != "" {
		return false, true, 0
	}
	if _, open := p.unanswered(); open {
		return false, true, 0
	}
	for i, row := range valuer.OpenValues() {
		h.Say(row)
		answer, err := h.Ask(ctx, keepValueOrFollow)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return false, false, h.End(Ending{Word: model.Failed, What: "the answer could not be read: " + err.Error(), Steps: model.StepsOf(err)})
		}
		switch said := strings.ToLower(strings.TrimSpace(answer)); said {
		case coreapi.ValueKeep, coreapi.ValueFollow:
			valuer.AnswerValue(i, said)
			answered = true
		}
	}
	return answered, true, 0
}
