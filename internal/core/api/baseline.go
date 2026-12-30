package coreapi

// gragas baseline: the plan that records one baseline in the project's
// baselines file, or lowers the count of one recorded (spec 16.7), checked
// against the release the project's lock names. The count is the person's:
// gragas runs no tool to count it, and a count may only fall
// (gates.ratchets.1). A tool's own baseline file is read, never written (S60).

import (
	"context"
	"strconv"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Baseline is the change that records the baseline count asks for in the
// project la names, or lowers the one of its id. A request with a field
// missing or not what the baselines file holds is refused as usage; a rule
// no id or alias of the locked release names, a count above the recorded
// one, a later zero-by, a baseline the tool's own file counts and a
// baselines file not in gragas's own form when it is to change are refused;
// none reads further. A request that changes nothing is a plan with nothing
// to do.
func Baseline(ctx context.Context, p port.Ports, ask model.ChangeAsk, la LedgerAsk, count model.CountBaseline) (*Change, *model.Refusal, error) {
	at := la.at(la.Project.Files.Baselines, "baseline "+count.ID)
	return ledgerChange(ctx, p, ask, ledgerAsk[model.Baselines, model.CountBaseline, project.Counted]{kind: baselinesLedger(), at: at, req: count}, ledgerWrite[project.Counted]{
		plan: func(_ context.Context, r ledgerRead[project.Counted], command string, mask func(string) string) (model.Plan, error) {
			return planBaseline(r, command, mask), nil
		},
		render: func(_ []byte, g project.Counted) ([]byte, error) { return project.RenderBaselines(g.Next) },
		closing: func(g project.Counted, say func(string) string) string {
			x := g.Baseline
			if g.Closed() {
				return "baseline " + say(x.ID) + " is closed at zero for " + say(x.Rule)
			}
			return "baseline " + say(x.ID) + " is recorded at " + strconv.Itoa(x.Count) + " for " + say(x.Rule)
		},
	})
}

// planBaseline is the plan of b for command: nothing to do when the request
// changes nothing the file holds, and otherwise the one baseline recorded
// or changed. The delta names the baseline by its id and what changed, never
// a path: a path names the project's files, and the delta is what the
// journal keeps (S13). Each word of the sections is shown as mask has it.
func planBaseline(b ledgerRead[project.Counted], command string, mask func(string) string) model.Plan {
	out := model.Plan{Command: command, Inputs: []model.Input{b.input()}}
	if b.got.Already {
		return out
	}
	x, was := b.got.Baseline, b.got.Was
	entity := "baseline:" + x.ID
	var changes []model.Change
	if !b.got.Recorded {
		changes = append(changes, model.Change{Entity: entity, Field: "count", After: strconv.Itoa(x.Count)})
	} else {
		if x.Count != was.Count {
			changes = append(changes, model.Change{Entity: entity, Field: "count", Before: strconv.Itoa(was.Count), After: strconv.Itoa(x.Count)})
		}
		if x.Owner != was.Owner {
			changes = append(changes, model.Change{Entity: entity, Field: "owner", Before: was.Owner, After: x.Owner})
		}
		if x.ZeroBy != was.ZeroBy {
			changes = append(changes, model.Change{Entity: entity, Field: "zero_by", Before: was.ZeroBy, After: x.ZeroBy})
		}
		if x.Ticket != was.Ticket {
			changes = append(changes, model.Change{Entity: entity, Field: "ticket", Before: was.Ticket, After: x.Ticket})
		}
	}
	out.Delta = model.Delta{Changes: changes}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section { return baselineSections(b, say) })
	return out
}

// baselineSections are the sections of b's plan as say lets their words be said.
func baselineSections(b ledgerRead[project.Counted], say func(string) string) []model.Section {
	x, was := b.got.Baseline, b.got.Was
	counted := "baseline " + say(x.ID) + ": " + say(x.Rule) + " counted for " + say(x.Tool)
	var lines []string
	where := saidBy("/", b.file, say)
	switch {
	case !b.got.Recorded:
		lines = append(lines, counted+" at "+strconv.Itoa(x.Count), "owner "+say(x.Owner)+", zero by "+x.ZeroBy+", ticket "+say(x.Ticket))
		if b.exists {
			where += ": one baseline added"
		} else {
			where += ": made, with one baseline"
		}
	default:
		where += ": baseline " + say(x.ID) + " changed"
		lines = append(lines, counted)
		if x.Count != was.Count {
			lines = append(lines, "count "+strconv.Itoa(was.Count)+" -> "+strconv.Itoa(x.Count))
		}
		if x.Owner != was.Owner {
			lines = append(lines, "owner "+say(was.Owner)+" -> "+say(x.Owner))
		}
		if x.ZeroBy != was.ZeroBy {
			lines = append(lines, "zero by "+was.ZeroBy+" -> "+x.ZeroBy)
		}
		if x.Ticket != was.Ticket {
			lines = append(lines, "ticket "+say(was.Ticket)+" -> "+say(x.Ticket))
		}
	}
	state := "open: the count may only shrink"
	if b.got.Closed() {
		state = "closed at zero: the record stays"
	}
	lines = append(lines, "state "+state, "last counted by "+say(x.Counted.By)+" on "+x.Counted.On)
	return []model.Section{
		{Title: "what changes", Lines: lines},
		{Title: "what is written where", Lines: []string{where}},
	}
}
