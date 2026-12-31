package coreapi

// The answers of a person to a setting two rulebooks set two ways: who goes
// first, the pin's prefer, and whose value holds, a line of change with over
// (spec S39). The plan of init, upgrade and switch writes them into the pin.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// BookChoice says that at the settings of Rule that two rulebooks set two
// ways, the value Book gives holds.
type BookChoice struct {
	Book string
	Rule model.RuleID
	// Reason is why, which a looser value can't do without.
	Reason string
	// Tool and Key are the one setting answered, empty for each setting of
	// the rule.
	Tool, Key string
}

// BookAnswers are what the command answers for the rulebooks of the pin.
type BookAnswers struct {
	// Prefer are rulebooks, the one that goes first before the next; nil
	// keeps the pin's.
	Prefer []string
	Choose []BookChoice
	// Ask puts a question to the person about a setting no answer is for and
	// only they can decide; nil where nobody can be asked. A zero choice
	// leaves it unanswered.
	Ask func(context.Context, BookQuestion) (BookChoice, error)
	// left are the questions the person left open, so that a later reading of
	// the project puts none of them again
	left []string
}

// BookQuestion is one setting two rulebooks set two ways that only a person
// can decide: the plugin can't say which value is looser, or the rulebook
// that goes first has the looser one.
type BookQuestion struct {
	Tool, Key string
	// Unranked says the plugin can't say which value is looser.
	Unranked bool
	Sides    []BookSide
}

// BookSide is what one rulebook gives the setting, and whether a choice of it
// is looser than another side's value, so that it wants a reason.
type BookSide struct {
	Book, Value string
	Rule        model.RuleID
	Looser      bool
}

// looserThan are the rulebooks of sides whose value the value is looser than.
func looserThan(rank link.Rank, key string, value any, sides []bookValue) []string {
	var out []string
	for _, s := range sides {
		if link.ValueAgainst(rank, key, s.value, value) == plugin.WordWeaker {
			out = append(out, s.book)
		}
	}
	return out
}

// preferred is pin with the order of prefer the command gave, where it gave
// one that names rulebooks of the pin, each once.
func preferred(pin model.Pin, prefer []string) (model.Pin, error) {
	if len(prefer) == 0 {
		return pin, nil
	}
	listed := rulebookNames(pin.Entries())
	for i, name := range prefer {
		if !slices.ContainsFunc(pin.Entries(), func(e model.PinEntry) bool { return e.Rulebook == name }) {
			return pin, notReadyAnswer("--prefer %s: the pin lists no rulebook of that name; it lists %s", name, listed)
		}
		if slices.Contains(prefer[:i], name) {
			return pin, notReadyAnswer("--prefer %s is given twice", name)
		}
	}
	pin.Prefer = slices.Clone(prefer)
	return pin, nil
}

// asked are the choices of a, with the person's to each question of done that
// only they can decide and no choice answers. An answer is kept on a, so that a
// later reading of the project puts no question again.
func (a *BookAnswers) asked(ctx context.Context, done []bookSettled, prefer []string, rank func(string) link.Rank) ([]BookChoice, error) {
	choices := slices.Clone(a.Choose)
	if a.Ask == nil {
		return choices, nil
	}
	for _, s := range done {
		if s.by == byLine || chosenFor(choices, s) >= 0 {
			continue
		}
		q, only := questionOf(s, prefer, rank(s.tool))
		put := fmt.Sprintf("%+v", q)
		if !only || slices.Contains(a.left, put) {
			continue
		}
		c, err := a.Ask(ctx, q)
		if err != nil {
			return nil, fmt.Errorf("the question about %s %s: %w", s.tool, s.key, err)
		}
		if c.Book == "" {
			a.left = append(a.left, put)
			continue
		}
		c.Tool, c.Key = q.Tool, q.Key
		choices = append(choices, c)
		a.Choose = append(a.Choose, c)
	}
	return choices, nil
}

// chosenLine is the line of change that answers s with c, and what the plan
// says of it.
func chosenLine(c BookChoice, s bookSettled, rank link.Rank) (model.PinChange, string, error) {
	side := slices.IndexFunc(s.sides, func(v bookValue) bool { return v.book == c.Book })
	if side < 0 {
		return model.PinChange{}, "", notReadyAnswer("--choose %s:%s: %s gives %s %s no value; choose one of %s", c.Book, c.Rule, c.Book, s.tool, s.key, sidesBooks(s.sides))
	}
	value := s.sides[side].value
	looser := looserThan(rank, s.key, value, s.sides)
	reason := c.Reason
	if reason == "" {
		if len(looser) > 0 {
			return model.PinChange{}, "", notReadyAnswer("--choose %s:%s: %s is looser than the value of %s, so say why: --choose %s:%s:<reason>",
				c.Book, c.Rule, valueShown(value), strings.Join(looser, " and "), c.Book, c.Rule)
		}
		reason = "the value of " + c.Book + ", chosen for the project"
	}
	line := model.PinChange{Rule: string(c.Rule), Tool: s.tool, Key: s.key, Value: value, Reason: reason}
	for _, v := range s.sides {
		line.Over = append(line.Over, model.PinOver{Book: v.book, Value: v.value})
	}
	s.by, s.holds, s.line = byLine, value, 0
	said := s.tool + " " + s.key + ": " + holdsSaid(s)
	if len(looser) > 0 {
		said += "; this value is looser than that of " + strings.Join(looser, " and ") + ", as: " + reason
	}
	return line, said, nil
}

// sameAnswer is line with what the project wrote on an earlier line of was
// that gives the same answer: who answers for it, who agreed, the day to look
// again, and the reason where the choice names none.
func sameAnswer(line model.PinChange, reasoned bool, was []model.PinChange) model.PinChange {
	same := func(k model.PinChange) bool {
		return k.Rule == line.Rule && k.Tool == line.Tool && k.Key == line.Key && project.SameValue(k.Value, line.Value) &&
			len(k.Over) == len(line.Over) && !slices.ContainsFunc(line.Over, func(o model.PinOver) bool {
			return !slices.ContainsFunc(k.Over, func(w model.PinOver) bool { return w.Book == o.Book && project.SameValue(w.Value, o.Value) })
		})
	}
	if i := slices.IndexFunc(was, same); i >= 0 {
		line.Owner, line.ApprovedBy, line.ReviewBy = was[i].Owner, was[i].ApprovedBy, was[i].ReviewBy
		if !reasoned {
			line.Reason = was[i].Reason
		}
	}
	return line
}

// writeChoices is pin with the lines of choices, each in place of the line it
// answers again or that moved, and done with what each line settles. A line
// that refuse does not let through is not written.
func writeChoices(pin model.Pin, done []bookSettled, choices []BookChoice, stale []staleLine, rank func(string) link.Rank, refuse func(model.PinChange) error) (model.Pin, []string, error) {
	var rows []string
	var added []model.PinChange
	out := map[int]bool{} // the lines answered again, by their place in the pin
	used := make([]bool, len(choices))
	for i := range done {
		s := &done[i]
		at := chosenFor(choices, *s)
		if at < 0 {
			continue
		}
		used[at] = true
		line, said, err := chosenLine(choices[at], *s, rank(s.tool))
		if err != nil {
			return pin, nil, err
		}
		line = sameAnswer(line, choices[at].Reason != "", pin.Changes)
		if err := refuse(line); err != nil {
			return pin, nil, notReadyAnswer("--choose %s:%s: %s", choices[at].Book, choices[at].Rule, err)
		}
		if s.line > 0 {
			out[s.at] = true
		}
		for _, k := range stale {
			if k.tool == s.tool && k.key == s.key {
				out[k.at] = true
			}
		}
		added = append(added, line)
		s.by, s.holds, s.line = byLine, line.Value, 0
		rows = append(rows, said)
	}
	for i, c := range choices {
		if !used[i] {
			return pin, nil, notReadyAnswer("--choose %s:%s: no setting of that rule is set two ways by two rulebooks", c.Book, c.Rule)
		}
	}
	if len(added) > 0 {
		pin.Changes = replaced(pin.Changes, out, added)
	}
	return pin, rows, nil
}

// replaced is lines without those at the places of out, and added after them.
func replaced(lines []model.PinChange, out map[int]bool, added []model.PinChange) []model.PinChange {
	var kept []model.PinChange
	for i, k := range lines {
		if !out[i] {
			kept = append(kept, k)
		}
	}
	return append(kept, added...)
}

// wholeIDs are choices with the id of each rule whole. The command splits at
// the first colons, so where the id of a later rulebook's rule starts with the
// rulebook's name, the rest of the id is at the head of the reason.
func wholeIDs(choices []BookChoice, pin model.Pin) []BookChoice {
	out := slices.Clone(choices)
	for i := range out {
		c := &out[i]
		if c.Reason != "" && slices.ContainsFunc(pin.Entries(), func(e model.PinEntry) bool { return e.Rulebook == string(c.Rule) }) {
			first, rest, _ := strings.Cut(c.Reason, ":")
			c.Rule, c.Reason = c.Rule+model.RuleID(":"+first), rest
		}
	}
	return out
}

// answeredOver is what answers are written over: the day, the rulebooks'
// joined book, and the mask of what a refusal says.
type answeredOver struct {
	day  string
	book model.Book
	say  func(string) string
	// unwritten says that the project has no pin file yet.
	unwritten bool
}
