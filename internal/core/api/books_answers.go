package coreapi

// The answers of a person to a setting two rulebooks set two ways: who goes
// first, the pin's prefer, and whose value holds, a line of change with over
// (spec S39). The plan of init, upgrade and switch writes them into the pin.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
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

// answeredPin is the pin of l with what answers give written into it, over
// the rulebooks' rules of over, joined and not yet settled. rows say each setting
// two rulebooks still set two ways, or that the answers decide, for the plan.
func answeredPin(ctx context.Context, p port.Ports, l project.Loaded, over answeredOver, answers *BookAnswers) (pin model.Pin, rows []string, err error) {
	day, book := over.day, over.book
	pin = l.Pin
	if answers == nil {
		answers = &BookAnswers{}
	}
	if pin, err = preferred(pin, answers.Prefer); err != nil {
		return pin, nil, err
	}
	answers.Choose = wholeIDs(answers.Choose, pin)
	if !slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return len(r.Books) > 0 }) {
		if len(answers.Choose) > 0 {
			return pin, nil, notReadyAnswer("--choose answers a setting two rulebooks set two ways, and the pin lists one rulebook")
		}
		return pin, nil, nil
	}
	l.Pin = pin
	met := book
	met.Rules = metRules(l, day, book)
	shared := keysOfTwoBooks(met)
	overs, err := overLines(l.PinPath, pin, book, day)
	if err != nil {
		return pin, nil, projectNotReady(err)
	}
	books := make(map[model.RuleID][]string, len(shared.Rules))
	for _, r := range shared.Rules {
		books[r.ID] = r.Books
	}
	rk := newRankers(p.Plugins, l.Root).reading(book.Identity)
	rank := rk.of(ctx)
	conflicts := link.Conflicts(rk.told(ctx, shared), rank)
	current, stale := linesAnswering(overs, conflicts, books, met.Rules, rank)
	done, _ := decided(conflicts, books, current, pin.Prefer, rank)
	defer func() {
		closed := rk.close()
		if _, unserved := errors.AsType[*UnservedTools](closed); closed != nil && !unserved && err == nil {
			err = closed
		}
	}()

	choices, err := answers.asked(ctx, done, pin.Prefer, rank)
	if err != nil {
		return pin, nil, err
	}
	asking := project.AskingOf(pin, book)
	if over.unwritten {
		asking = asking.Unwritten()
	}
	refuse := func(line model.PinChange) error { return lineRefused(asking.RefuseChange(line), over.say) }
	if pin, rows, err = writeChoices(pin, done, choices, stale, rank, refuse); err != nil {
		return pin, nil, err
	}
	for _, s := range done {
		if s.by == byNothing || s.by == byStricter {
			rows = append(rows, s.tool+" "+s.key+": "+holdsSaid(s))
		}
	}
	return pin, rows, nil
}

// questionOf is the question of s, and whether only a person can decide it.
func questionOf(s bookSettled, prefer []string, rank link.Rank) (BookQuestion, bool) {
	q := BookQuestion{Tool: s.tool, Key: s.key, Unranked: s.by == byNothing}
	ask := q.Unranked
	for _, v := range s.sides {
		looser := len(looserThan(rank, s.key, v.value, s.sides)) > 0
		q.Sides = append(q.Sides, BookSide{Book: v.book, Value: valueShown(v.value), Rule: v.rule, Looser: looser})
		// the rulebook that goes first wants the looser value, which holds
		// only by a person's yes
		if i := slices.IndexFunc(prefer, func(name string) bool {
			return slices.ContainsFunc(s.sides, func(x bookValue) bool { return x.book == name })
		}); i >= 0 && prefer[i] == v.book && looser {
			ask = true
		}
	}
	return q, ask
}

// chosenFor is the choice of choices that answers s, -1 for none.
func chosenFor(choices []BookChoice, s bookSettled) int {
	return slices.IndexFunc(choices, func(c BookChoice) bool {
		if c.Tool != "" && (c.Tool != s.tool || c.Key != s.key) {
			return false
		}
		return slices.ContainsFunc(s.sides, func(v bookValue) bool { return v.rule == c.Rule })
	})
}

func sidesBooks(sides []bookValue) string {
	names := make([]string, len(sides))
	for i, s := range sides {
		names[i] = s.book
	}
	return strings.Join(names, " and ")
}

func notReadyAnswer(format string, args ...any) error {
	return projectNotReady(fmt.Errorf("%w: "+format, append([]any{ErrNotReady}, args...)...))
}

// given says whether the command answers anything that the pin is to hold.
func (a *BookAnswers) given() bool { return a != nil && len(a.Prefer)+len(a.Choose) > 0 }

// bookSections is the section of a plan that says rows, none for no row.
func bookSections(rows []string, say func(string) string) []model.Section {
	if len(rows) == 0 {
		return nil
	}
	said := make([]string, len(rows))
	for i, row := range rows {
		said[i] = saidSentence(row, say)
	}
	s := model.Section{Title: "Settings two rulebooks set two ways", Lines: said}
	shown := s
	s.Shown = &shown
	return []model.Section{s}
}

// sameChange is whether a and b are one line of change as the pin was read.
func sameChange(a, b model.PinChange) bool {
	was, err := json.Marshal(a)
	now, other := json.Marshal(b)
	return err == nil && other == nil && a.Line == b.Line && bytes.Equal(was, now)
}

// commandAnswers is the pin with what the command answered, and the lines of
// change the answers were worked out over, which are never one without the
// other.
type commandAnswers struct {
	pin  model.Pin
	over []model.PinChange
}

// withAnswers is data, the pin with each edit made on the line it was for,
// with the prefer and the lines of change the command answered. An answer
// takes lines out and puts new ones last, so it is written after the edits,
// which find their lines by place.
func (w upgradeWrite) withAnswers(data []byte) ([]byte, error) {
	if w.answered == nil {
		return data, nil
	}
	pin, err := project.ParsePin(w.r.p.FileNames, w.r.l.PinPath, data)
	if err != nil {
		return nil, fmt.Errorf("read the edited pin: %w", err)
	}
	said, over := w.answered.pin, w.answered.over
	if len(pin.Changes) != len(over) {
		return nil, fmt.Errorf("the edited pin holds %d lines of change where %d were answered over", len(pin.Changes), len(over))
	}
	var lines []model.PinChange
	kept := 0
	for i, read := range over {
		if kept < len(said.Changes) && sameChange(read, said.Changes[kept]) {
			lines = append(lines, pin.Changes[i])
			kept++
		}
	}
	pin.Prefer, pin.Changes = said.Prefer, append(lines, said.Changes[kept:]...)
	return plannedPin(w.r.l.PinPath, data, pin)
}
