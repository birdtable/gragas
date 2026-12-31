package coreapi

// What an upgrade does with the pin's lines of change (spec S39, S71): a line
// whose rule moved goes the way a skip does, and one whose setting the release
// gives another value than the line replaced is asked about once. The project's
// value holds until it is answered.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// The answers to the question about a value, as AnswerValue takes them.
const (
	ValueKeep   = model.ValueKeep
	ValueFollow = model.ValueFollow
)

// valuesAsked is what a change holds of the question about values: the ones
// its last plan left open and the answers, by the line's place.
type valuesAsked struct {
	// open are the questions as a person is asked them, in words the names
	// list lets be said, and at the line of each one's place in the pin's change
	open    []string
	at      []int
	answers map[int]string
}

// OpenValues are the values the plan made last leaves open to ask.
func (c *Change) OpenValues() []string {
	if c.values == nil {
		return nil
	}
	return c.values.open
}

// OpenRows are the questions about a value the plan made last leaves open, as
// a screen says them: OpenValues, and each nested project's, which is never
// asked.
func (c *Change) OpenRows() []string {
	rows := slices.Clone(c.OpenValues())
	if c.elsewhere != nil {
		rows = append(rows, c.elsewhere()...)
	}
	return rows
}

// AnswerValue answers the row of OpenValues at place row, for the plans made
// from here on: ValueKeep or ValueFollow.
func (c *Change) AnswerValue(row int, answer string) {
	if c.values.answers == nil {
		c.values.answers = map[int]string{}
	}
	c.values.answers[c.values.at[row]] = answer
}

// judgeChanges finds what the move from from to to does with the lines of
// change, and leaves in the pin the upgrade builds by the lines as they are
// after it. The pin as it was stays beside it, for the write.
func (w *upgradeWrite) judgeChanges(asked *valuesAsked, from, to pinnedRelease) error {
	w.changesWere = w.r.l.Pin.Changes
	if asked != nil {
		asked.open, asked.at = nil, nil
	}
	if len(w.changesWere) == 0 || to.pin.version == w.r.lock.ReleaseVersion() {
		return nil
	}
	w.moved = project.ChangeMoves(w.changesWere, from.book().Rules, to.book().Rules, to.pin.version)
	after := rekeyedChanges(w.changesWere, w.moved)
	grouped, err := w.judgeWords(asked, from, to, after)
	if err != nil {
		return err
	}
	var followed []int
	for i, line := range w.changesWere {
		if grouped[i] {
			continue
		}
		v, moved, err := movedValue(line, after[i], from.book(), to.book(), w.r.lock.Asked)
		if err != nil {
			return err
		}
		if !moved {
			continue
		}
		v.At = i
		if asked != nil {
			v.Answer = asked.answers[i]
		}
		if v.Answer == "" {
			w.leaveOpen(asked, i, v)
		}
		if v.Answer == model.ValueFollow {
			followed = append(followed, i)
		}
		w.values = append(w.values, v)
	}
	followed = append(followed, w.followWords(after)...)
	slices.Sort(followed)
	for _, i := range slices.Backward(followed) {
		after = slices.Delete(after, i, i+1)
	}
	w.r.l.Pin.Changes = after
	return nil
}

// rekeyedChanges is lines with the rule each of moves gives.
func rekeyedChanges(lines []model.PinChange, moves []project.ChangeMove) []model.PinChange {
	out := slices.Clone(lines)
	for _, m := range moves {
		if m.To != "" {
			out[m.At].Rule = string(m.To)
		}
	}
	return out
}

// judgeSwitched is judgeChanges for a switch from from to to, which rewrites
// the lines of moved and judges those of judged, each under the rule it counts
// for. Nobody is asked: each value and word the
// target gives otherwise is left open, and one the lock holds open stays so.
func (w *upgradeWrite) judgeSwitched(moved, judged []project.ChangeMove, from, to pinnedRelease) error {
	w.changesWere, w.moved = w.r.l.Pin.Changes, moved
	after := rekeyedChanges(w.changesWere, judged)
	grouped, err := w.judgeWords(nil, from, to, after)
	if err != nil {
		return err
	}
	for i, line := range w.changesWere {
		if grouped[i] {
			continue
		}
		v, gave, err := movedValue(line, after[i], from.book(), to.book(), w.r.lock.Asked)
		if err != nil {
			return err
		}
		if gave {
			v.At = i
			w.leaveOpen(nil, i, v)
			w.values = append(w.values, v)
		}
	}
	w.r.l.Pin.Changes = rekeyedChanges(w.changesWere, moved)
	return nil
}

// leaveOpen keeps the question v, of the line at place at, for the plan and for
// who asks.
func (w *upgradeWrite) leaveOpen(asked *valuesAsked, at int, v project.ChangeValue) {
	say := w.r.say
	row := fmt.Sprintf("change of %s: the rulebook's %s %s was %s and is %s, yours is %s",
		say(v.Line.Rule), say(v.Tool), say(v.Key), say(v.Old), say(v.New), say(v.Mine))
	w.openRows = append(w.openRows, row)
	if asked != nil {
		asked.open, asked.at = append(asked.open, row), append(asked.at, at)
	}
}

// followWords takes out of after what the followed questions about words take
// out, and gives the places of the lines that keep nothing.
func (w *upgradeWrite) followWords(after []model.PinChange) []int {
	var gone []int
	for _, q := range w.words {
		if q.Answer != model.ValueFollow {
			continue
		}
		for _, l := range q.Lines {
			k, keeps := l.Followed(after[l.At])
			after[l.At] = k
			if !keeps {
				gone = append(gone, l.At)
			}
		}
	}
	return gone
}

// judgeWords finds the questions about the lines that word a rule, where after
// are the lines with the ids their rules have under to, and gives the places of
// the lines those are about.
func (w *upgradeWrite) judgeWords(asked *valuesAsked, from, to pinnedRelease, after []model.PinChange) (map[int]bool, error) {
	before, err := exampleDigests(w.r.p, w.r.say, releaseExamples(from), from.book().Rules, w.changesWere)
	if err != nil {
		return nil, err
	}
	is, err := exampleDigests(w.r.p, w.r.say, releaseExamples(to), to.book().Rules, after)
	if err != nil {
		return nil, err
	}
	questions, grouped := project.WordsMove{Was: w.changesWere, Now: after, Old: from.book().Rules, New: to.book().Rules,
		OldExamples: before, NewExamples: is, Asked: w.r.lock.Asked}.Questions()
	for _, q := range questions {
		at := q.Lines[0].At
		if asked != nil {
			q.Answer = asked.answers[at]
		}
		if q.Answer == "" {
			row := q.Row(w.r.say)
			w.openRows = append(w.openRows, row)
			if asked != nil {
				asked.open, asked.at = append(asked.open, row), append(asked.at, at)
			}
		}
		w.words = append(w.words, q)
	}
	return grouped, nil
}

// movedValue is line's question under the release to, where as is the line
// with the id its rule has there. The line's was is believed only where it is
// from's value or a question the lock holds open, since a person can write
// one; the value it replaced is else from's. moved is false where to's is that
// value, or where from's is to's too and the lock holds no question of it. The
// lock holds a question under the setting's tool and key in from, which to may
// name otherwise.
func movedValue(line, as model.PinChange, from, to model.Book, asked []model.LockAsked) (v project.ChangeValue, moved bool, err error) {
	tool, key, now, ok := project.ReleaseValue(to.Rules, as)
	if !ok || line.Value == nil {
		return v, false, nil
	}
	v = project.ChangeValue{Line: line, Tool: tool, Key: key, NewValue: now}
	if v.New, err = valueSaid(now); err != nil {
		return v, false, fmt.Errorf("a value of %s cannot be said: %w", key, err)
	}
	var before, held string
	askedTool, askedKey, old, known := project.ReleaseValue(from.Rules, line)
	if !known {
		askedTool, askedKey = tool, key
	}
	if known {
		if before, err = valueSaid(old); err != nil {
			return v, false, fmt.Errorf("a value of %s cannot be said: %w", key, err)
		}
	}
	if line.Was != nil {
		if held, err = valueSaid(line.Was); err != nil {
			return v, false, fmt.Errorf("a value of %s cannot be said: %w", key, err)
		}
	}
	open := line.Was != nil && slices.Contains(asked, model.LockAsked{Tool: askedTool, Key: askedKey, Was: held})
	switch {
	case open || known && line.Was != nil && held == before:
		v.OldValue, v.Old = line.Was, held
	case known:
		v.OldValue, v.Old = old, before
	default:
		return v, false, nil
	}
	if v.Mine, err = valueSaid(line.Value); err != nil {
		return v, false, fmt.Errorf("a value of %s cannot be said: %w", key, err)
	}
	return v, v.Old != v.New && (open || before != v.New), nil
}

// openBelow are the nested projects' open questions, each naming its folder.
func (a upgradingAll) openBelow(mask func(string) string) []string {
	var out []string
	for _, u := range a.each {
		if !a.nests(u) {
			continue
		}
		in := saidBy("/", u.folder, mask) + ": "
		for _, row := range u.open {
			out = append(out, in+row)
		}
	}
	return out
}
