package project

// What an upgrade makes of the pin's lines of change: a line whose rule moved
// is re-keyed as a skip is (S71), and one whose setting the release gives
// another value is asked about, and kept, followed or left open.

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pinedit"
)

// ChangeValue is a line of change whose setting the release moved to gives a
// value other than the one the line replaced.
type ChangeValue struct {
	// At is the line's place in the pin's change, from 0.
	At        int
	Line      model.PinChange
	Tool, Key string
	// Old is the value the line replaced, New the one the release moved to
	// gives, and Mine the project's, each as canonical JSON.
	Old, New, Mine string
	// OldValue and NewValue are Old and New as the pin writes them.
	OldValue, NewValue any
	Answer             string
}

// ChangeEdit is what one line of change becomes.
type ChangeEdit struct {
	At int
	// Rule is the rule the line names, and To the id it is re-keyed to, "" to
	// leave it.
	Rule string
	To   model.RuleID
	// Was is the value to write as was, nil to leave it.
	Was any
	// Words is what to write as was_words, nil to leave it, and Unset the
	// members to take out.
	Words  *model.PinWords
	Unset  []string
	Remove bool
}

// ChangeEdits are what the plan of in writes into the lines of change, in order
// of the lines. A line left open is written only where its was is not the old value.
func (in UpgradeInput) ChangeEdits() []ChangeEdit {
	at := map[int]*ChangeEdit{}
	edit := func(i int, rule string) *ChangeEdit {
		if at[i] == nil {
			at[i] = &ChangeEdit{At: i, Rule: rule}
		}
		return at[i]
	}
	for _, m := range in.Moved {
		if m.To != "" {
			edit(m.At, m.Line.Rule).To = m.To
		}
	}
	for _, v := range in.Values {
		switch {
		case v.Answer == model.ValueFollow:
			edit(v.At, v.Line.Rule).Remove = true
		case v.Answer == model.ValueKeep:
			edit(v.At, v.Line.Rule).Was = v.NewValue
		case !SameValue(v.Line.Was, v.OldValue):
			edit(v.At, v.Line.Rule).Was = v.OldValue
		}
	}
	for _, q := range in.Words {
		for _, l := range q.Lines {
			l.edit(edit(l.At, l.Line.Rule), q.Answer)
		}
	}
	out := make([]ChangeEdit, 0, len(at))
	for _, e := range at {
		out = append(out, *e)
	}
	slices.SortFunc(out, func(a, b ChangeEdit) int { return cmp.Compare(a.At, b.At) })
	return out
}

// EditsAfter are edits as they are written once RekeyLines has written moves
// into the pin file: an edit of a line it re-keyed names the line's new id.
func EditsAfter(edits []ChangeEdit, file string, moves []LineMove) []ChangeEdit {
	out := slices.Clone(edits)
	for i, e := range out {
		for _, m := range moves {
			if m.File != file || m.What != "change" || m.At != e.At || m.Was != e.Rule {
				continue
			}
			out[i].Rule = string(m.To)
			if e.To == m.To {
				out[i].To = ""
			}
		}
	}
	return out
}

// Asked are the rows of the questions the plan of in leaves open, for the lock.
func (in UpgradeInput) Asked() []model.LockAsked {
	var out []model.LockAsked
	for _, v := range in.Values {
		row := model.LockAsked{Tool: v.Tool, Key: v.Key, Was: v.Old}
		if v.Answer == "" && !slices.Contains(out, row) {
			out = append(out, row)
		}
	}
	for _, q := range in.Words {
		for _, row := range q.Open {
			if q.Answer == "" && !slices.Contains(out, row) {
				out = append(out, row)
			}
		}
	}
	return out
}

// EditChanges is the pin was with the edits made in its lines of change, and
// every other byte as it was. change is taken out with its last line.
func EditChanges(was []byte, edits []ChangeEdit) ([]byte, error) {
	const list = "change"
	for _, e := range edits {
		if !lineHolds(was, list, e.At, "rule", e.Rule) {
			return nil, &FileError{finding(".gragas/pin.json", ordered.ElementLine(was, list, e.At),
				"change %d no longer holds the rule %s, so it is not rewritten: run the upgrade again", e.At+1, e.Rule)}
		}
		var err error
		line := "/" + list + "/" + strconv.Itoa(e.At)
		if e.To != "" && !e.Remove {
			if was, err = rekey(was, list, e.At, e.Rule, e.To); err != nil {
				return nil, err
			}
		}
		if e.Was != nil && !e.Remove {
			if was, err = pinedit.Set(was, line, "was", []byte(ordered.JSON(orderedValue(e.Was), -1)), readsAsJSON); err != nil {
				return nil, fmt.Errorf("write was: %w", err)
			}
		}
		if e.Remove {
			continue
		}
		if was, err = editWords(was, list, line, e); err != nil {
			return nil, err
		}
	}
	was, err := removeChanges(was, edits)
	if err != nil {
		return nil, err
	}
	return pinFits(was)
}

// removeChanges is the pin was without the lines edits take out.
func removeChanges(was []byte, edits []ChangeEdit) ([]byte, error) {
	const list = "change"
	// the last line first, so that each place still holds its line
	for _, e := range slices.Backward(edits) {
		if !e.Remove {
			continue
		}
		var err error
		if linesOf(was, list) == 1 {
			was, err = pinedit.Unset(was, "", list, readsAsJSON)
		} else {
			was, err = pinedit.Remove(was, "/"+list, e.At, readsAsJSON)
		}
		if err != nil {
			return nil, fmt.Errorf("take a line of change out: %w", err)
		}
	}
	return was, nil
}

// linesOf is how many lines the pin data holds in list.
func linesOf(data []byte, list string) int {
	doc, _, err := pinJSON(data)
	if err != nil {
		return 0
	}
	top, ok := doc.(*ordered.Map)
	if !ok {
		return 0
	}
	return len(top.List(list))
}

// changeLines are the lines of change moved re-keys and values answers or
// leaves open, as a plan's delta has them.
func changeLines(moved []ChangeMove, values []ChangeValue, words []WordsQuestion) []model.Change {
	var out []model.Change
	for _, m := range moved {
		if m.To != "" {
			out = append(out, model.Change{Entity: "change:" + m.Line.Rule, Field: "rule", Before: m.Line.Rule, After: string(m.To)})
		}
	}
	for _, q := range words {
		for _, l := range q.Lines {
			entity := "change:" + l.Line.Rule
			switch {
			case q.Answer == model.ValueFollow:
				for _, member := range l.Drop {
					out = append(out, model.Change{Entity: entity, Field: member, Before: "the project's"})
				}
			case q.Answer == model.ValueKeep && len(l.Drop) > 0:
				out = append(out, model.Change{Entity: entity, Field: "was_words", After: "kept"})
			}
		}
	}
	for _, v := range values {
		entity := "change:" + v.Line.Rule
		switch {
		case v.Answer == model.ValueFollow:
			out = append(out, model.Change{Entity: entity, Field: "value", Before: v.Mine})
		case v.Answer == model.ValueKeep:
			out = append(out, model.Change{Entity: entity, Field: "was", Before: v.Old, After: v.New})
		case !SameValue(v.Line.Was, v.OldValue):
			out = append(out, model.Change{Entity: entity, Field: "was", After: v.Old})
		}
	}
	return out
}

// valueLines say each question with its three values, and what became of it.
func valueLines(values []ChangeValue, say func(string) string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		became := "the question is open, and the project's value holds"
		switch v.Answer {
		case model.ValueKeep:
			became = "kept"
		case model.ValueFollow:
			became = "followed, so the line is taken out"
		}
		out[i] = "change of " + say(v.Line.Rule) + ": the rulebook's " + say(v.Tool) + " " + say(v.Key) + " was " + say(v.Old) +
			" and is " + say(v.New) + ", the project's is " + say(v.Mine) + ": " + became
	}
	return out
}

// line is m as the plan says it, its words as say has them.
func (m ChangeMove) line(say func(string) string) string {
	what := "re-keyed: "
	if m.To == "" {
		what = "redundant, and kept: "
	}
	return "change of " + say(m.Line.Rule) + ": " + what + m.Why(say)
}

// editWords writes what e says of the words of the line of list it is of, the
// object line of was.
func editWords(was []byte, list, line string, e ChangeEdit) ([]byte, error) {
	var err error
	if e.Words != nil {
		if was, err = pinedit.Set(was, line, "was_words", []byte(ChangeWordsSaid(*e.Words)), readsAsJSON); err != nil {
			return nil, fmt.Errorf("write was_words: %w", err)
		}
	}
	for _, member := range e.Unset {
		if !lineHas(was, list, e.At, member) {
			continue
		}
		if was, err = pinedit.Unset(was, line, member, readsAsJSON); err != nil {
			return nil, fmt.Errorf("take %s out of a line of change: %w", member, err)
		}
	}
	return was, nil
}

// ChangeWordsSaid is w as a line of change writes it.
func ChangeWordsSaid(w model.PinWords) string {
	m := map[string]any{}
	for k, v := range map[string]string{"sentence": w.Sentence, "reason_text": w.ReasonText, "examples": w.Examples} {
		if v != "" {
			m[k] = v
		}
	}
	return ordered.JSON(orderedValue(m), -1)
}

// lineHas says whether line i of list in data has the member name.
func lineHas(data []byte, list string, i int, name string) bool {
	doc, _, err := pinJSON(data)
	top, ok := doc.(*ordered.Map)
	if err != nil || !ok || i >= len(top.List(list)) {
		return false
	}
	line, ok := top.List(list)[i].(*ordered.Map)
	if !ok {
		return false
	}
	_, has := line.Get(name)
	return has
}
