package coreapi

// The answer that keeps a weaker line's value for good: a line of change in
// the pin, with the release's value it replaces.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A valueKept is the line of change that keeps one open line's value.
type valueKept struct {
	line model.PinChange
	// of is the tool and key of the setting, which line may leave unsaid
	tool, key string
	// settle reads the line against the pin and the answers given so far
	settle func(line model.PinChange, added []model.PinChange, skips []model.Skip) ([]project.Changed, error)
}

// valueOf is the line of change that keeps what line, of tool, gives, nil
// where it gives no other value of one setting of its rule.
func (w weakerLines) valueOf(at project.WeakLine, tool string, line plugin.CompareLine) *valueKept {
	theirs, ours := canonText(line.Theirs), canonText(line.Ours)
	if len(at.Rules) != 1 || theirs == "" || ours == "" {
		return nil
	}
	kept, of, key, ok := project.KeptValue(w.got.book.Rules, at.Rules[0], tool, theirs, func(v any) bool {
		c, err := link.Canon(v)
		return err == nil && canonText(c) == ours
	})
	if !ok || w.valueMoved(at.Rules[0], of, key, ours) {
		return nil
	}
	if !slices.Contains(at.Folders, "") {
		kept.In = slices.Clone(at.Folders)
	}
	pin, path, rules, day := w.l.Pin, w.l.PinPath, w.got.book.Rules, w.own.keep.today
	return &valueKept{line: kept, tool: of, key: key, settle: func(line model.PinChange, added []model.PinChange, skips []model.Skip) ([]project.Changed, error) {
		all, err := project.Changes(path, slices.Concat(pin.Changes, added, []model.PinChange{line}), rules,
			project.TakeOf(pin, rules), slices.Concat(pin.Skips, skips), day)
		if err != nil {
			return nil, fmt.Errorf("%w", err)
		}
		// the answers' own are the last that count
		return all[len(all)-len(added)-1:], nil
	}}
}

// valueMoved says whether what is in force for rule's settings of tool is not
// the release's in a way that hides which setting has ours: the one at key is
// given another value, or another one is given ours, by a line of change or by
// a row that waits. A line of change with in counts as one of the whole
// project, which offers less and never another setting.
func (w weakerLines) valueMoved(rule model.RuleID, tool, key, ours string) bool {
	hides := func(at string, v any) bool {
		c, err := link.Canon(v)
		return err != nil || (canonText(c) == ours) != (at == key)
	}
	all, err := project.Changes(w.l.PinPath, slices.Concat(w.l.Pin.Changes, w.own.keep.changed), w.got.book.Rules,
		project.TakeOf(w.l.Pin, w.got.book.Rules), w.l.Pin.Skips, w.own.keep.today)
	if err != nil {
		return true
	}
	for _, c := range project.ChangedRules(all, w.got.book.Rules)[rule] {
		if c.Tool == tool && hides(c.Key, c.Line.Value) {
			return true
		}
	}
	return w.l.Records.Lock != nil && slices.ContainsFunc(w.l.Records.Lock.Waits, func(r model.LockWait) bool {
		return r.Rule == rule && r.Tool == tool && r.Held != nil && hides(r.Key, r.Held.Value)
	})
}

// Offers says whether line's value can be kept for good: it gives its setting
// another value, and no line of the pin or answer gives it one there.
func (c *Change) Offers(line OpenLine) bool {
	if line.value == nil || c.question.valueHeld(line) {
		return false
	}
	_, err := line.value.settle(line.value.line, c.question.changed, c.question.added)
	return err == nil
}

// KeepValue adds the line of change that keeps line's value, for reason, to
// what the change plans from here on.
func (c *Change) KeepValue(line OpenLine, reason string) error {
	if err := c.CheckSkipField(SkipReason, reason); err != nil {
		return err
	}
	if !c.Offers(line) || reason == "" {
		return fmt.Errorf("a value is kept with a reason, for a line that gives one setting another value")
	}
	kept := line.value.line
	kept.Reason = reason
	settled, err := line.value.settle(kept, c.question.changed, c.question.added)
	if err != nil {
		return fmt.Errorf("%w", err)
	}
	c.question.changed = append(c.question.changed, kept)
	c.question.settled, c.question.settle = settled, line.value.settle
	c.question.taken = append(c.question.taken, takeOut(line))
	return nil
}

// valueHeld says whether a line of change answered for already gives line's
// setting the value line has, where line has it.
func (k *keeping) valueHeld(line OpenLine) bool {
	return line.value != nil && slices.ContainsFunc(k.changed, func(c model.PinChange) bool {
		asked := line.value.line
		return c.Rule == asked.Rule && c.Tool == asked.Tool && c.Key == asked.Key &&
			project.SameValue(c.Value, asked.Value) && slices.Equal(c.In, asked.In)
	})
}

// sameSetting says whether a and b give one setting one value.
func sameSetting(a, b *valueKept) bool {
	return a.tool == b.tool && a.key == b.key && project.SameValue(a.line.Value, b.line.Value)
}

// skipsHeld holds skips to the lines of change answered for: a rule left out
// has no value to change.
func (k *keeping) skipsHeld(skips []model.Skip) error {
	if len(k.changed) == 0 {
		return nil
	}
	last := len(k.changed) - 1
	_, err := k.settle(k.changed[last], k.changed[:last], skips)
	return err
}

// answers is how many lines of the pin the answers add.
func (k *keeping) answers() int { return len(k.added) + len(k.changed) }

// takeOut says which line of the project's own the kept value has said again:
// gragas writes nothing into that file.
func takeOut(line OpenLine) string {
	if line.Span == "" {
		return "take out what " + line.File + " says of it yourself"
	}
	return "take out " + line.Span + " of " + line.File + " yourself"
}

// valueText is v, a value a pin's line holds, as canonical JSON.
func valueText(v any) string {
	c, err := link.Canon(v)
	if err != nil {
		return err.Error()
	}
	return canonText(c)
}

// changeRow says the line of change kept.
func changeRow(c model.PinChange, say func(string) string) string {
	return say(c.Rule) + ": kept for good, as the pin's change line " + say(project.ChangeLine(c))
}
