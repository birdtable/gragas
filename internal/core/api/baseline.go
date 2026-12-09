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

// BaselineAsk is what a baseline is asked: the project found from Start, its
// pin at PinFile, read through Project, and the count Count asks for.
type BaselineAsk struct {
	Start, PinFile string
	Project        ProjectAsk
	Count          model.CountBaseline
}

// Baseline is the change that records the baseline ba.Count asks for in the
// project ba names, or lowers the one of its id. A request with a field
// missing or not what the baselines file holds is refused as usage; a rule
// no id or alias of the locked release names, a count above the recorded
// one, a later zero-by, a baseline the tool's own file counts and a
// baselines file not in gragas's own form when it is to change are refused;
// none reads further. A request that changes nothing is a plan with nothing
// to do.
func Baseline(ctx context.Context, p port.Ports, ask model.ChangeAsk, ba BaselineAsk) (*Change, *model.Refusal, error) {
	at := ledgerAt{start: ba.Start, pinFile: ba.PinFile, pask: ba.Project, name: ba.Project.Files.Baselines, label: "baseline " + ba.Count.ID}
	return ledgerChange(ctx, p, ask, ledgerAsk[model.Baselines, model.CountBaseline, project.Counted]{kind: baselinesLedger(), at: at, req: ba.Count}, ledgerWrite[project.Counted]{
		plan:   planBaseline,
		render: func(g project.Counted) []byte { return project.RenderBaselines(g.Next) },
		closing: func(g project.Counted) string {
			x := g.Baseline
			if g.Closed() {
				return "baseline " + x.ID + " is closed at zero for " + x.Rule
			}
			return "baseline " + x.ID + " is recorded at " + strconv.Itoa(x.Count) + " for " + x.Rule
		},
	})
}

// planBaseline is the plan of b for command: nothing to do when the request
// changes nothing the file holds, and otherwise the one baseline recorded
// or changed. The delta names the baseline by its id and what changed, never
// a path: a path names the project's files, and the delta is what the
// journal keeps (S13).
func planBaseline(b ledgerRead[project.Counted], command string) model.Plan {
	out := model.Plan{Command: command, Inputs: []model.Input{b.input()}}
	if b.got.Already {
		return out
	}
	x, was := b.got.Baseline, b.got.Was
	entity := "baseline:" + x.ID
	var changes []model.Change
	var lines []string
	where := b.file + ": baseline " + x.ID + " changed"
	switch {
	case !b.got.Recorded:
		changes = append(changes, model.Change{Entity: entity, Field: "count", After: strconv.Itoa(x.Count)})
		lines = append(lines, "baseline "+x.ID+": "+x.Rule+" counted for "+x.Tool+" at "+strconv.Itoa(x.Count),
			"owner "+x.Owner+", zero by "+x.ZeroBy)
		where = b.file + ": one baseline added"
		if !b.exists {
			where = b.file + ": made, with one baseline"
		}
	default:
		lines = append(lines, "baseline "+x.ID+": "+x.Rule+" counted for "+x.Tool)
		if x.Count != was.Count {
			changes = append(changes, model.Change{Entity: entity, Field: "count", Before: strconv.Itoa(was.Count), After: strconv.Itoa(x.Count)})
			lines = append(lines, "count "+strconv.Itoa(was.Count)+" -> "+strconv.Itoa(x.Count))
		}
		if x.Owner != was.Owner {
			changes = append(changes, model.Change{Entity: entity, Field: "owner", Before: was.Owner, After: x.Owner})
			lines = append(lines, "owner "+was.Owner+" -> "+x.Owner)
		}
		if x.ZeroBy != was.ZeroBy {
			changes = append(changes, model.Change{Entity: entity, Field: "zero_by", Before: was.ZeroBy, After: x.ZeroBy})
			lines = append(lines, "zero by "+was.ZeroBy+" -> "+x.ZeroBy)
		}
	}
	state := "open: the count may only shrink"
	if b.got.Closed() {
		state = "closed at zero: the record stays"
	}
	lines = append(lines, "state "+state, "last counted by "+x.Counted.By+" on "+x.Counted.On)
	out.Delta = model.Delta{Changes: changes}
	out.Sections = []model.Section{
		{Title: "what changes", Lines: lines},
		{Title: "what is written where", Lines: []string{where}},
	}
	return out
}
