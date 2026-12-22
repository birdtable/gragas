package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// ProveLink is a tool whose cases link a folder of the project.
type ProveLink struct {
	Tool, Folder string
	// Unnamed is that the cases are not run: the level is isolated and the
	// person did not name it.
	Unnamed bool
}

// ready is jobs without those of the stuck tools, whose cells are then kept
// as a tool this machine does not run has them kept. It names in out each
// stuck tool a chosen rule binds, with why, and returns those names.
func (w proveWriting) ready(jobs []proof.Job, chosen map[model.RuleID]bool, out *Proved) ([]proof.Job, []string) {
	var ready, stuck []proof.Job
	for _, j := range jobs {
		if _, ok := w.stuck[j.Tool]; ok {
			stuck = append(stuck, j)
			continue
		}
		ready = append(ready, j)
	}
	held, _ := proveOnly(stuck, chosen)
	var names []string
	for _, j := range held {
		if slices.Contains(names, j.Tool) {
			continue
		}
		names = append(names, j.Tool)
		if out.Missing == nil {
			out.Missing = map[string]string{}
		}
		out.Missing[j.Tool] = w.stuck[j.Tool]
	}
	out.Unserved = append(out.Unserved, names...)
	slices.Sort(out.Unserved)
	return ready, names
}

// links names in out the planned jobs that link a folder, and leaves out
// those the level does not allow: at the isolated level what a tool loads
// from the project can read and write this account's files and use the
// network, so it is run only when the person named the level. Their stale
// cells are not kept, so they never stand as proven.
func (w proveWriting) links(jobs []proof.Job, out *Proved) []proof.Job {
	unnamed := w.ask.Level == model.Isolated && !w.ask.LevelNamed
	var run []proof.Job
	for _, j := range jobs {
		if j.Resolve == (model.Link{}) {
			run = append(run, j)
			continue
		}
		l := ProveLink{Tool: j.Tool, Folder: j.Resolve.Path, Unnamed: unnamed}
		if !slices.Contains(out.Linked, l) {
			out.Linked = append(out.Linked, l)
		}
		if !unnamed {
			run = append(run, j)
		}
	}
	return run
}

// unrun keeps a run that left a tool out from ending done: stuck are the
// tools that could not be run, and out.Linked those the level did not allow.
func (w proveWriting) unrun(stuck []string, out *Proved) {
	names := slices.Clone(stuck)
	for _, l := range out.Linked {
		if l.Unnamed {
			names = append(names, l.Tool)
		}
	}
	if len(names) == 0 {
		return
	}
	out.Current = false
	if w.ask.Apply && out.Word == model.Done {
		slices.Sort(names)
		out.Word, out.Why = model.Findings, "not every cell was proved: "+joinNames(names)+" not run"
	}
}
