package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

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
// network, so it is run only when the person named the level. The same holds
// for a tool whose plugin does not name the config files it runs as code
// (unlisted): a missing list is no empty one. What grid holds for a case left
// out stays in the plan's kept cells, as it was: a run takes no result away
// that it did not make again.
func (w *proveWriting) links(jobs []proof.Job, grid []model.Cell, out *Proved) []proof.Job {
	unnamed := w.ask.Level == model.Isolated && !w.ask.LevelNamed
	var run []proof.Job
	for _, j := range jobs {
		open := w.unlisted(j)
		if j.Resolve == (model.Link{}) && !open {
			run = append(run, j)
			continue
		}
		l := model.ProveLink{Tool: j.Tool, Folder: j.Resolve.Path, Unnamed: unnamed}
		at := slices.IndexFunc(out.Linked, func(o model.ProveLink) bool { return o.Tool == l.Tool && o.Folder == l.Folder })
		if at < 0 {
			at, out.Linked = len(out.Linked), append(out.Linked, l)
		}
		out.Linked[at].Unlisted = out.Linked[at].Unlisted || open
		if !unnamed {
			run = append(run, j)
			continue
		}
		was := cellsOfJob(grid, j)
		w.planned.Kept = append(w.planned.Kept, was...)
		out.Linked[at].Stands = out.Linked[at].Stands || slices.ContainsFunc(was, hasResult)
	}
	return run
}

// unlisted is whether j would place an example at the isolated level for a tool
// whose manifest has no code_configs, so that none could be weighed by its name.
func (w proveWriting) unlisted(j proof.Job) bool {
	return j.Tool != proof.Program && j.Level == model.Isolated && w.served[j.Tool].Manifest().CodeConfigs == nil && slices.ContainsFunc(j.Cases, proof.Places)
}

// hasResult is whether c holds what a run found, which a cell not run does not.
func hasResult(c model.Cell) bool {
	return c.Result == model.TruthPass || c.Result == model.TruthFail || c.Result == model.TruthReviewed
}

// cellsOfJob is the cells of grid for the cases of j.
func cellsOfJob(grid []model.Cell, j proof.Job) []model.Cell {
	cases := map[model.CellKey]bool{}
	for _, c := range j.Cases {
		cases[model.CellKey{Binding: proof.BindingText(c.Binding.Ref(c.Rule)), ToolVersion: j.Version}] = true
	}
	var out []model.Cell
	for _, c := range grid {
		if cases[c.Key()] {
			out = append(out, c)
		}
	}
	return out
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
