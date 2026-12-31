package project

// The refusal of a command that would write a line of skip or change without a
// field asked of it: it is refused before it is written, and shown with each
// missing field to fill in.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// fieldToFill is what stands in a shown line for a field it lacks.
func fieldToFill(field string) string {
	switch field {
	case FieldReason:
		return `"<why>"`
	case FieldOwner:
		return `"<who answers for it>"`
	case FieldApprovedBy:
		return `"<who agreed>"`
	}
	return `"<YYYY-MM-DD>"`
}

// RefuseSkip is nil where s, a line a command is about to write, holds every
// field asked of it, and else the *WaiveRefused that names each it lacks and
// who asks, and shows the line to write by hand.
func (a Asking) RefuseSkip(s model.Skip) error { return a.refuse(shownSkip{skip: s}) }

// RefuseChange is RefuseSkip for c, a line of change.
func (a Asking) RefuseChange(c model.PinChange) error { return a.refuse(shownChange{change: c}) }

// writtenLine is a line a command is about to write.
type writtenLine interface {
	// held is the member of the pin that holds the line, its rule, what is
	// asked of it and what it holds of that.
	held(a Asking) (member, rule string, asks []Asked, has LineFields)
	// lacking is the line shown with each field of lacks to fill in.
	lacking(lacks []string) any
}

func (w shownSkip) held(a Asking) (string, string, []Asked, LineFields) {
	s := w.skip
	return "skip", s.Rule, a.Skip(s), LineFields{Reason: s.Reason, Owner: s.Owner, ApprovedBy: s.ApprovedBy, ReviewBy: s.ReviewBy}
}

func (w shownSkip) lacking(lacks []string) any { return shownSkip{w.skip, lacks} }

func (w shownChange) held(a Asking) (string, string, []Asked, LineFields) {
	c := w.change
	return "change", c.Rule, a.Change(c), LineFields{Reason: c.Reason, Owner: c.Owner, ApprovedBy: c.ApprovedBy, ReviewBy: c.ReviewBy}
}

func (w shownChange) lacking(lacks []string) any { return shownChange{w.change, lacks} }

func (a Asking) refuse(line writtenLine) error {
	member, rule, asks, has := line.held(a)
	var lacks []string
	var missing []any
	var format []string
	for _, asked := range asks {
		if has.Of(asked.Field) != "" {
			continue
		}
		lacks = append(lacks, asked.Field)
		format = append(format, "%s, which %s for")
		missing = append(missing, ownWord(asked.Field), asked.By())
	}
	if lacks == nil {
		return nil
	}
	hint := wayOn{said: said{`write the line into "%s" of .gragas/pin.json yourself, with what stands in <> filled in: %s`, []any{ownWord(member), line.lacking(lacks)}}, advice: true}
	if a.unwritten {
		hint.said = said{`there is no .gragas/pin.json yet: write it with "format": %d, "rulebooks", "tags" and this line in "%s", with what stands in <> filled in: %s, then run gragas init without the flags that the file answers`, []any{PinFormat, ownWord(member), line.lacking(lacks)}}
	}
	return waiveRefused(false, hint, "a %s of %s needs "+strings.Join(format, ", and "), append([]any{ownWord(member), rule}, missing...)...)
}

// shownChange is a line of change told in words, in the order gragas writes its
// members, with what stands for each field of lacks. A "key" written as the pin
// writes it reads as a login, and the whole refusal would be hidden.
type shownChange struct {
	change model.PinChange
	lacks  []string
}

func (w shownChange) masked(mask func(string) string) any {
	c := w.change
	for _, v := range []*string{&c.Rule, &c.Tool, &c.Key, &c.Reason, &c.Owner, &c.ApprovedBy} {
		if *v != "" {
			*v = mask(*v)
		}
	}
	if !secretIn(c.Value) {
		c.Value = maskedValue(c.Value, mask)
	}
	over := make([]model.PinOver, len(c.Over))
	for i, o := range c.Over {
		over[i] = model.PinOver{Book: mask(o.Book), Value: o.Value}
		if !secretIn(o.Value) {
			over[i].Value = maskedValue(o.Value, mask)
		}
	}
	c.Over = over
	return shownChange{c, w.lacks}
}

func (w shownChange) String() string {
	c := w.change
	has := LineFields{Reason: c.Reason, Owner: c.Owner, ApprovedBy: c.ApprovedBy, ReviewBy: c.ReviewBy}
	var members []string
	add := func(name, value string) { members = append(members, name+" "+value) }
	add("rule", plainOrJSON(c.Rule))
	if c.Tool != "" {
		add("tool", plainOrJSON(c.Tool))
	}
	if c.Key != "" {
		add("key", plainOrJSON(c.Key))
	}
	add("value", jsonWord{c.Value}.String())
	if len(c.Over) > 0 {
		over := slices.Clone(c.Over)
		for i := range over {
			if secretIn(over[i].Value) {
				over[i].Value = hiddenWord
			}
		}
		add(overMember, asJSONText(plainPin(overTree(over))))
	}
	for _, name := range RequireFields() {
		v := has.Of(name)
		switch {
		case v != "":
			v = asJSONText(v)
		case slices.Contains(w.lacks, name):
			v = fieldToFill(name)
		default:
			continue
		}
		members = append(members, `"`+name+`": `+v)
	}
	return strings.Join(members, ", ")
}

// shownSkip is a line of skip as JSON, in the order gragas writes its members,
// with what stands for each field of lacks.
type shownSkip struct {
	skip  model.Skip
	lacks []string
}

func (w shownSkip) masked(mask func(string) string) any {
	s := w.skip
	for _, v := range []*string{&s.Rule, &s.Reason, &s.Owner, &s.ApprovedBy} {
		if *v != "" {
			*v = mask(*v)
		}
	}
	in := make([]string, len(s.In))
	for i, p := range s.In {
		in[i] = SaidBy("/", p, func(part string) string { return SaidBy(`\`, part, mask) })
	}
	s.In = in
	return shownSkip{s, w.lacks}
}

func (w shownSkip) String() string {
	s := w.skip
	has := LineFields{Reason: s.Reason, Owner: s.Owner, ApprovedBy: s.ApprovedBy, ReviewBy: s.ReviewBy}
	var members []string
	add := func(name, value string) { members = append(members, `"`+name+`": `+value) }
	field := func(name string) {
		if v := has.Of(name); v != "" {
			add(name, asJSONText(v))
			return
		}
		for _, lacked := range w.lacks {
			if lacked == name {
				add(name, fieldToFill(name))
			}
		}
	}
	add("rule", asJSONText(s.Rule))
	if len(s.In) > 0 {
		add("in", asJSONText(s.In))
	}
	field(FieldReason)
	if s.Until != "" {
		add("until", asJSONText(s.Until))
	}
	field(FieldOwner)
	field(FieldApprovedBy)
	field(FieldReviewBy)
	return "{" + strings.Join(members, ", ") + "}"
}
