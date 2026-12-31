package run

// The questions about the project's weaker lines, asked before the plan: each
// answer that keeps a line adds its skips or its change to the plan, and nothing is written
// before the yes to that plan.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// A Keeper is a Changer whose plan leaves lines open that a person may keep.
type Keeper interface {
	// OpenLines are the lines the plan made last leaves open to ask.
	OpenLines() []coreapi.OpenLine
	// CheckSkipField holds one answer to what its field of a skip holds.
	CheckSkipField(field, value string) error
	// StillOpen is line with what no answer has covered, and false where one
	// has covered it all.
	StillOpen(line coreapi.OpenLine) (coreapi.OpenLine, bool)
	// Keep keeps line to the day until, "" for good.
	Keep(line coreapi.OpenLine, until, reason, owner string) error
	// Offers says whether line's value alone can be kept for good.
	Offers(line coreapi.OpenLine) bool
	// KeepValue keeps line's value for good, for reason.
	KeepValue(line coreapi.OpenLine, reason string) error
}

const followOrKeep = "follow the rule, keep your line for good, or keep it until a date? (follow, keep or date; enter leaves it as it is) "

// followKeepOrValue is followOrKeep where the line's value alone can be kept.
const followKeepOrValue = "follow the rule, keep this value for good, keep your line for good, or keep it until a date? " +
	"(follow, value, keep or date; enter leaves it as it is) "

// A skipQuestion is one field of a skip as a person is asked for it.
type skipQuestion struct {
	field, prompt string
}

// askedFirst is out after the questions about its lines and values: the plan
// made again where one was answered. ended says the run is over, with code.
func askedFirst(ctx context.Context, h Host, p Plan, out coreapi.Outcome) (coreapi.Outcome, bool, int) {
	kept, ok, code := keepLines(ctx, h, p, out.Plan)
	if !ok {
		return out, true, code
	}
	answered, ok, code := askValues(ctx, h, p, out.Plan)
	if !ok || !kept && !answered {
		return out, !ok, code
	}
	again, ok := p.Change.Preview(ctx)
	if !ok {
		return again, true, endOutcome(h, p, again)
	}
	return again, false, 0
}

// keepLines asks about each open line of p's plan, and says whether one was
// kept, so the plan is another. ok is false where the run ended, with code.
// The end of the input ends the questions and decides nothing further.
func keepLines(ctx context.Context, h Host, p Plan, made model.Plan) (kept, ok bool, code int) {
	keeper, asks := p.Change.(Keeper)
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
	for _, listed := range keeper.OpenLines() {
		line, open := keeper.StillOpen(listed)
		if !open {
			h.Say(listed.Row)
			h.Say("not asked: an answer above keeps " + named(listed.Rules) + " already")
			continue
		}
		one, err := askLine(ctx, h, keeper, line)
		kept = kept || one
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return false, false, h.End(Ending{Word: model.Failed, What: "the answer could not be read: " + err.Error(), Steps: model.StepsOf(err)})
		}
	}
	return kept, true, 0
}

// askLine asks about one line, and says whether it was kept.
func askLine(ctx context.Context, h Host, keeper Keeper, line coreapi.OpenLine) (bool, error) {
	h.Say(line.Row)
	prompt, offered := followOrKeep, keeper.Offers(line)
	if offered {
		prompt = followKeepOrValue
	}
	answer, err := h.Ask(ctx, prompt)
	if err != nil {
		return false, fmt.Errorf("the line: %w", err)
	}
	var questions []skipQuestion
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "follow":
		h.Say(followed(line))
		return false, nil
	case "value":
		if !offered {
			return false, nil
		}
		return keepValue(ctx, h, keeper, line)
	case "keep":
		h.Say("keeping it for good adds a skip of " + named(line.Rules) + " to " + line.Pin + " with no end: " +
			wholeRule(line) + " left out " + where(line) + ", not only this value, and check lists the line on each run")
		questions = []skipQuestion{{field: coreapi.SkipReason, prompt: "why, in one sentence? "}}
	case "date":
		h.Say("keeping it adds a skip of " + named(line.Rules) + " to " + line.Pin + ": to that day " +
			wholeRule(line) + " left out " + where(line) + ", not only this value")
		questions = []skipQuestion{
			{field: coreapi.SkipUntil, prompt: "keep it until which day? (YYYY-MM-DD) "},
			{field: coreapi.SkipReason, prompt: "why, in one sentence? "},
			{field: coreapi.SkipOwner, prompt: "who answers for it? "},
		}
	default:
		return false, nil
	}
	answers := map[string]string{}
	for _, q := range questions {
		value, given, err := askField(ctx, h, keeper, q)
		if err != nil || !given {
			return false, err
		}
		answers[q.field] = value
	}
	if err := keeper.Keep(line, answers[coreapi.SkipUntil], answers[coreapi.SkipReason], answers[coreapi.SkipOwner]); err != nil {
		h.Say(err.Error())
		return false, nil
	}
	return true, nil
}

// keepValue asks why line's value is kept, and keeps it where a reason is given.
func keepValue(ctx context.Context, h Host, keeper Keeper, line coreapi.OpenLine) (bool, error) {
	h.Say("keeping this value for good adds a change of " + named(line.Rules) + " to " + line.Pin +
		": the rule stays on, with your line's value " + where(line))
	reason, given, err := askField(ctx, h, keeper, skipQuestion{field: coreapi.SkipReason, prompt: "why, in one sentence? "})
	if err != nil || !given {
		return false, err
	}
	if err := keeper.KeepValue(line, reason); err != nil {
		h.Say(err.Error())
		return false, nil
	}
	return true, nil
}

// askField asks q until its answer holds, and says whether there is one.
func askField(ctx context.Context, h Host, keeper Keeper, q skipQuestion) (string, bool, error) {
	for {
		answer, err := h.Ask(ctx, q.prompt)
		if err != nil {
			return "", false, fmt.Errorf("its %s: %w", q.field, err)
		}
		if answer = strings.TrimSpace(answer); answer == "" {
			return "", false, nil
		}
		refused := keeper.CheckSkipField(q.field, answer)
		if refused == nil {
			return answer, true, nil
		}
		h.Say(refused.Error())
	}
}

// followed says what to take out, which gragas leaves to the person.
func followed(line coreapi.OpenLine) string {
	const nothing = " yourself: that file is yours to change, and your "
	switch {
	case line.Span == "":
		return "take it out of " + line.File + nothing + "setting wins while it is there"
	case strings.HasPrefix(line.Span, "lines "):
		return "take out " + line.Span + " of " + line.File + nothing + "lines win while they are there"
	}
	return "take out " + line.Span + " of " + line.File + nothing + "line wins while it is there"
}

func named(rules []string) string { return strings.Join(rules, " and ") }

// wholeRule says that what a skip leaves out is a rule, or several.
func wholeRule(line coreapi.OpenLine) string {
	if len(line.Rules) > 1 {
		return "the whole rules are"
	}
	return "the whole rule is"
}

func where(line coreapi.OpenLine) string {
	if len(line.Folders) == 0 {
		return "of this project"
	}
	return "in " + strings.Join(line.Folders, ", ")
}
