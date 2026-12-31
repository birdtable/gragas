package coreapi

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
	"github.com/birdtable/gragas/internal/port"
)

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
