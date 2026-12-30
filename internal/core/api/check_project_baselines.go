package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// notCheckedGrowth begins the row of a baseline growth that was not checked.
const notCheckedGrowth = "whether a baseline grew since the merge base was not checked: "

// baselineChecks adds to out what the project's baselines say (spec 16.7): a
// baseline past its zero-by that still counts something, and one whose count
// is above the count the same baseline holds in the file at the merge base of
// HEAD and the base ref, since a count may only shrink. A baseline the file
// at the merge base does not hold is judged with the others of its rule and
// tool (growthAcrossIDs), so a new id is no way around the ratchet. Each
// finding names the baseline's id, its rule and its tool. With no date, the
// zero-by is not judged; with no git, no base ref, or a merge base or file
// that cannot be read, the growth is not; a row says which, naming no tool,
// so the check still ends done. The record of a baseline that points at the
// tool's own baseline file (S60) is ratcheted as any other, and the file's
// own count is toolFileChecks'. Nothing is written: a baseline file, the
// project's or the tool's own, is never written.
func baselineChecks(ctx context.Context, p port.Ports, l project.Loaded, today string, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	now := l.Records.Baselines.Baselines
	name := ask.Files.Baselines
	if name == "" || len(now) == 0 {
		return out
	}
	file := path.Join(l.Folder, name)
	unjudged := 0
	for _, b := range now {
		switch {
		case b.Count == 0:
		case today == "":
			unjudged++
		case b.ZeroBy < today:
			out.Findings = append(out.Findings, gateFinding(model.GateBaselinePastZeroBy, "baseline "+b.ID, file, 0,
				baselineSays(b)+" still counts "+strconv.Itoa(b.Count)+" past its zero-by of "+b.ZeroBy,
				"bring the count to 0, or write a later zero_by with its reason in "+file))
		}
	}
	for _, b := range now {
		if b.Count > 0 && b.Ticket == "" {
			fix := "name its issue: gragas baseline " + b.ID + " --ticket <owner/repo#n> --apply"
			if b.ToolFile != "" {
				fix = "write ticket: owner/repo#N on it in " + file
			}
			out.Findings = append(out.Findings, gateFinding(model.GateBaselineNoTicket, "baseline "+b.ID, file, 0,
				baselineSays(b)+" still counts "+strconv.Itoa(b.Count)+" and names no ticket", fix))
		}
	}
	if unjudged > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the zero-by of " + model.Plural(unjudged, "baseline") + " was not checked: no date was given"})
	}
	base, why, linked := baselinesAtBase(ctx, p.Owned, l, file, ask)
	if linked != "" {
		out.Findings = append(out.Findings, gateFinding(model.GateBaselineGrown, "baselines", file, 0,
			linked+" is a symbolic link at the merge base, so no count was compared",
			"put the file itself there on the base branch, with no link on its path"))
		return out
	}
	if why != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: notCheckedGrowth + why})
		return out
	}
	was := map[string]int{}
	for _, b := range base.Baselines {
		was[b.ID] = b.Count
	}
	for _, b := range now {
		if before, ok := was[b.ID]; ok && b.Count > before {
			out.Findings = append(out.Findings, gateFinding(model.GateBaselineGrown, "baseline "+b.ID, file, 0,
				baselineSays(b)+" grew from "+strconv.Itoa(before)+" at the merge base to "+strconv.Itoa(b.Count)+"; a count may only shrink",
				"fix the new "+b.Tool+" findings rather than count them, and write the count back to "+strconv.Itoa(before)+" in "+file))
		}
	}
	return growthAcrossIDs(now, base.Baselines, file, out)
}

// baselineKey is what a baseline counts: one rule's debt for one tool. The
// model holds no path, so a rule and a tool are the whole key.
type baselineKey struct{ rule, tool string }

// baselineSide is the baselines of one key on one side of the merge base.
type baselineSide struct {
	ids   []string
	count int
}

// with is s with b added: its id and its count.
func (s *baselineSide) with(b model.Baseline) *baselineSide {
	if s == nil {
		s = &baselineSide{}
	}
	s.ids = append(s.ids, b.ID)
	s.count += b.Count
	return s
}

// growthAcrossIDs is the ratchet keyed on what a baseline counts, not on its
// id: for each rule and tool, the ids new at the head taken together against
// the ids the merge base held that are gone at the head. A sum above the gone
// sum is growth, and the finding names every id on both sides, so a baseline
// removed and written again under a new id, or split in two, at a higher
// count reads as grown. With no id gone for the rule and tool, the new ids
// are new, not grown. An id both sides hold is judged by its own count, in
// baselineChecks.
func growthAcrossIDs(now, base []model.Baseline, file string, out model.ProjectCheck) model.ProjectCheck {
	kept := map[string]bool{}
	for _, b := range now {
		kept[b.ID] = true
	}
	held := map[string]bool{}
	gone := map[baselineKey]*baselineSide{}
	for _, b := range base {
		held[b.ID] = true
		if k := (baselineKey{b.Rule, b.Tool}); !kept[b.ID] {
			gone[k] = gone[k].with(b)
		}
	}
	added := map[baselineKey]*baselineSide{}
	var order []baselineKey
	for _, b := range now {
		k := baselineKey{b.Rule, b.Tool}
		if held[b.ID] {
			continue
		}
		if added[k] == nil {
			order = append(order, k)
		}
		added[k] = added[k].with(b)
	}
	for _, k := range order {
		a, g := added[k], gone[k]
		if g == nil || a.count <= g.count {
			continue
		}
		noun := "baseline "
		if len(a.ids) > 1 {
			noun = "baselines "
		}
		out.Findings = append(out.Findings, gateFinding(model.GateBaselineGrown, noun+strings.Join(a.ids, ", "), file, 0,
			noun+strings.Join(a.ids, ", ")+" for "+k.rule+" ("+k.tool+"), new since the merge base, count "+strconv.Itoa(a.count)+
				", above the "+strconv.Itoa(g.count)+" of "+strings.Join(g.ids, ", ")+", gone since; a count may only shrink, whatever its id",
			"fix the new "+k.tool+" findings rather than count them, and bring the count of "+k.rule+" for "+k.tool+" to "+strconv.Itoa(g.count)+" or below in "+file))
	}
	return out
}

// baselineSays is how a finding names b: its id, its rule and its tool.
func baselineSays(b model.Baseline) string {
	return "baseline " + b.ID + " for " + b.Rule + " (" + b.Tool + ")"
}

// baselinesAtBase reads the baselines file as the merge base of HEAD and the
// base ref holds it: none when the base lacks the file, or why it could not.
func baselinesAtBase(ctx context.Context, owned port.Owned, l project.Loaded, file string, ask ProjectAsk) (held model.Baselines, why, linked string) {
	if ask.OpenHistory == nil {
		return model.Baselines{}, "this build reads no git history", ""
	}
	if ask.BaseRef == "" {
		return model.Baselines{}, "no base ref is named: set " + BaseRefKey + " in the settings file, or " + BaseRefVar, ""
	}
	h, err := ask.OpenHistory()
	if err != nil {
		return model.Baselines{}, "the history could not be opened: " + err.Error(), ""
	}
	base, err := h.Base(ctx, l.Root, ask.BaseRef, "HEAD")
	if err != nil {
		return model.Baselines{}, "no merge base of " + ask.BaseRef + " and HEAD: " + err.Error(), ""
	}
	data, err := h.Blob(ctx, l.Root, base, file)
	switch {
	case errors.Is(err, port.ErrLinked):
		return model.Baselines{}, "", linkPath(err, file)
	case errors.Is(err, fs.ErrNotExist):
		return model.Baselines{}, "the base has no baselines, so no count was compared", ""
	case err != nil:
		return model.Baselines{}, file + " could not be read at the merge base: " + err.Error(), ""
	}
	held, err = parseBaselines(owned, ask.NamesFile, file+" at the merge base", data)
	if err != nil {
		return model.Baselines{}, err.Error(), ""
	}
	return held, "", ""
}

// linkPath is the path of the link an error matching port.ErrLinked names, or
// file when it names none.
func linkPath(err error, file string) string {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Path
	}
	return file
}
