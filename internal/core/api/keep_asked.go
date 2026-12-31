package coreapi

// The question about a weaker line: which lines a plan leaves open, and the
// skips the answers add to the pin. The skips are part of the plan, so they
// are written with it, after its yes, and by nothing else.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// The fields of a skip a person is asked for, as CheckSkipField names them.
const (
	SkipUntil  = model.SkipUntil
	SkipReason = model.SkipReason
	SkipOwner  = model.SkipOwner
)

// An OpenLine is one weaker line of the project's that a person can be asked
// about, in words the names list lets be said.
type OpenLine struct {
	// Row says the line, its value and the release's.
	Row string
	// File holds it, and Span is "line 3" or "lines 3 to 5" there, "" for a
	// config that is code, where no line is known.
	File, Span string
	// Pin is the file a kept line is written into.
	Pin string
	// Rules are the rules a skip would leave out, and Folders where, none for
	// the whole project.
	Rules, Folders []string

	// file is the line's file by its own name, which File may mask
	file string
	line project.WeakLine
	// standing are the skips the pin holds
	standing []model.Skip
	// value keeps its value for good, nil where no line of change can
	value *valueKept
	// asking is what is asked of a line that keeps it
	asking project.Asking
}

// keeping is what a change holds of the question: the lines its last plan
// left open and the skips answered for.
type keeping struct {
	pin   string // from the root
	say   func(string) string
	today string
	open  []OpenLine
	added []model.Skip
	// changed are the lines of change answered for, settled as their rules
	// read them by settle
	changed []model.PinChange
	settled []project.Changed
	settle  func(model.PinChange, []model.PinChange, []model.Skip) ([]project.Changed, error)
	// taken are the lines of the project's own that a kept value has said again
	taken []string
	// own are the project's lines that are weaker than the release, or of an
	// effect that can't be told, as the plan made last compared them
	own []project.PlanOwn
}

// comparing starts a comparison of the project's own lines: what an earlier one
// found is let go. A change that keeps nothing has none.
func (k *keeping) comparing() {
	if k != nil {
		k.own = nil
	}
}

// compared takes line, one of the project's own as its tool's plugin compared
// it: a weaker one, or one whose effect the plugin can't tell. A line may be
// read more than once.
func (k *keeping) compared(line plugin.CompareLine) {
	if k == nil {
		return
	}
	word := model.OwnWeaker
	if line.Verdict == plugin.VerdictStricter && line.Looser == nil {
		word = model.OwnUnjudged
	} else if line.Verdict != plugin.VerdictWeaker {
		return
	}
	own := project.PlanOwn{Rule: model.RuleID(line.Rule), File: line.File, Line: line.Line, Word: word}
	if !slices.Contains(k.own, own) {
		k.own = append(k.own, own)
	}
}

// newKeeping is the question of a change that writes the pin at pin.
func newKeeping(p port.Ports, pin string, say func(string) string) *keeping {
	return &keeping{pin: pin, say: say, today: p.Clock.Now().UTC().Format(time.DateOnly)}
}

// OpenLines are the weaker lines the plan made last leaves open to ask.
func (c *Change) OpenLines() []OpenLine {
	if c.question == nil {
		return nil
	}
	return c.question.open
}

// Keep adds the skips that keep line to the day until, "" for good, to what
// the change plans from here on. A field waive would refuse is refused in
// waive's words.
func (c *Change) Keep(line OpenLine, until, reason, owner string) error {
	skips, err := line.line.Kept(slices.Concat(line.standing, c.question.added), until, reason, owner, c.question.today)
	if err != nil {
		return fmt.Errorf("%w", err)
	}
	for _, s := range skips {
		if err := line.asking.RefuseSkip(s); err != nil {
			return lineRefused(err, c.question.say)
		}
	}
	if err := c.question.skipsHeld(slices.Concat(c.question.added, skips)); err != nil {
		return fmt.Errorf("%w", err)
	}
	c.question.added = append(c.question.added, skips...)
	return nil
}

// lineRefused is err, the refusal of a line a question would add, with the line
// to write beside what it says, as mask has its words.
func lineRefused(err error, mask func(string) string) error {
	refused, ok := errors.AsType[*project.WaiveRefused](err)
	if !ok {
		return err
	}
	refused.Mask(mask)
	return fmt.Errorf("%w: %s", refused, refused.Hint)
}

// StillOpen is line with the rules no skip leaves out yet, and false where an
// answer for another line has covered them all.
func (c *Change) StillOpen(line OpenLine) (OpenLine, bool) {
	if c.question.valueHeld(line) {
		return line, false
	}
	open := line.line.Open(slices.Concat(line.standing, c.question.added), c.question.today)
	if len(open) == len(line.line.Rules) {
		return line, true
	}
	line.Rules = nil
	for _, rule := range open {
		line.Rules = append(line.Rules, c.question.say(string(rule)))
	}
	return line, len(open) > 0
}

// CheckSkipField holds one answer to what its field of a skip holds, as Keep
// will: field is one of project's.
func (c *Change) CheckSkipField(field, value string) error {
	if err := project.SkipField(field, value, c.question.today); err != nil {
		return fmt.Errorf("%w", err)
	}
	return nil
}

// ask has the plans of c carry the skips k is given.
func (c *Change) ask(k *keeping) {
	c.question = k
	c.spec.Scope = append(c.spec.Scope, k.pin)
	plan, render := c.spec.Plan, c.spec.Render
	c.spec.Plan = func(ctx context.Context) (model.Plan, error) {
		k.open = nil
		pl, err := plan(ctx)
		if err == nil && k.answers() > 0 {
			pl.Delta.Changes = append(pl.Delta.Changes, k.changes()...)
			pl.Sections = append(pl.Sections, k.section()...)
		}
		return pl, err
	}
	c.spec.Render = func(d model.Delta) ([]model.Target, error) {
		targets, err := render(d)
		if err != nil || k.answers() == 0 {
			return targets, err
		}
		return k.written(c.p.Tree, c.root, targets)
	}
}

// written is targets with the skips and changes added to the pin: to the pin the change
// writes anyway, or else to the one that is there.
func (k *keeping) written(tree port.Tree, root model.Root, targets []model.Target) ([]model.Target, error) {
	out := slices.Clone(targets)
	at := slices.IndexFunc(out, func(t model.Target) bool { return t.Path == k.pin })
	if at < 0 {
		was, err := tree.Read(root, k.pin)
		if err != nil {
			return nil, fmt.Errorf("read the pin: %w", err)
		}
		at, out = 0, slices.Insert(out, 0, model.Target{Path: k.pin, Before: digestOrNone(was), Data: was})
	}
	for _, s := range k.added {
		data, err := project.AddSkip(out[at].Data, s)
		if err != nil {
			return nil, fmt.Errorf("add the skip to the pin: %w", pinRefused(err))
		}
		out[at].Data = data
	}
	for _, c := range k.changed {
		data, err := project.AddChange(out[at].Data, c)
		if err != nil {
			return nil, fmt.Errorf("add the change to the pin: %w", pinRefused(err))
		}
		out[at].Data = data
	}
	return out, nil
}

func (k *keeping) changes() []model.Change {
	out := make([]model.Change, len(k.added))
	for i, s := range k.added {
		out[i] = model.Change{Entity: "skip:" + s.Rule, Field: "rule", After: s.Rule}
	}
	for _, c := range k.changed {
		out = append(out, model.Change{Entity: "change:" + c.Rule, Field: "value", Before: valueText(c.Was), After: valueText(c.Value)})
	}
	return out
}

func (k *keeping) section() []model.Section {
	return inBothForms(k.say, func(say func(string) string) []model.Section {
		lines := make([]string, len(k.added))
		for i, s := range k.added {
			row := say(s.Rule) + ": skipped"
			if len(s.In) > 0 {
				folders := make([]string, len(s.In))
				for j, folder := range s.In {
					folders[j] = saidBy("/", folder, say)
				}
				row += " in " + strings.Join(folders, ", ")
			}
			reason := project.NoReason
			if s.Reason != "" {
				reason = `"` + say(s.Reason) + `"`
			}
			if s.Until == "" {
				lines[i] = row + " for good, " + reason
				continue
			}
			lines[i] = row + " to " + s.Until + ", owner " + say(s.Owner) + ": " + reason
		}
		for _, c := range k.changed {
			lines = append(lines, changeRow(c, say))
		}
		for _, take := range k.taken {
			lines = append(lines, say(take))
		}
		return []model.Section{{Title: "Lines you keep", Lines: lines}}
	})
}

// asProjectNames are folders, from the root, as folder's project names them: ""
// for its own and for one above it, the rest for one below. One beside it is
// none of the project's and is left out.
func asProjectNames(folders []string, folder string) []string {
	if folder == "" || folder == "." {
		return slices.Clone(folders)
	}
	out := []string{}
	for _, f := range folders {
		rest, below := strings.CutPrefix(f, folder+"/")
		switch {
		case below:
			out = append(out, rest)
		case f == "" || f == "." || f == folder || strings.HasPrefix(folder, f+"/"):
			out = append(out, "")
		}
	}
	return out
}
