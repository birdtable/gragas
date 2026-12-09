package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strconv"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// notCheckedGrowth begins the row of a baseline growth that was not checked.
const notCheckedGrowth = "whether a baseline grew since the merge base was not checked: "

// baselineChecks adds to out what the project's baselines say (spec 16.7): a
// baseline past its zero-by that still counts something, and one whose count
// is above the count the same baseline holds in the file at the merge base of
// HEAD and the base ref, since a count may only shrink. A baseline the file
// at the merge base does not hold is new, and is not growth. Each finding
// names the baseline's id, its rule and its tool. With no date, the zero-by is
// not judged; with no git, no base ref, or a merge base or file that cannot
// be read, the growth is not; a row says which, naming no tool, so the check
// still ends done. Nothing is written: a baseline file, the project's or the
// tool's own, is read and never written.
func baselineChecks(ctx context.Context, l project.Loaded, name, today string, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	now := l.Records.Baselines.Baselines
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
	if unjudged > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the zero-by of " + model.Plural(unjudged, "baseline") + " was not checked: no date was given"})
	}
	base, why := baselinesAtBase(ctx, l, file, ask)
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
	return out
}

// baselineSays is how a finding names b: its id, its rule and its tool.
func baselineSays(b model.Baseline) string {
	return "baseline " + b.ID + " for " + b.Rule + " (" + b.Tool + ")"
}

// baselinesAtBase reads the baselines file as the merge base of HEAD and the
// base ref holds it: none when the base lacks the file, or why it could not.
func baselinesAtBase(ctx context.Context, l project.Loaded, file string, ask ProjectAsk) (model.Baselines, string) {
	if ask.OpenHistory == nil {
		return model.Baselines{}, "this build reads no git history"
	}
	if ask.BaseRef == "" {
		return model.Baselines{}, "no base ref is named: set " + BaseRefKey + " in the settings file, or " + BaseRefVar
	}
	h, err := ask.OpenHistory()
	if err != nil {
		return model.Baselines{}, "the history could not be opened: " + err.Error()
	}
	base, err := h.Base(ctx, l.Root, ask.BaseRef, "HEAD")
	if err != nil {
		return model.Baselines{}, "no merge base of " + ask.BaseRef + " and HEAD: " + err.Error()
	}
	data, err := h.Blob(ctx, l.Root, base, file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return model.Baselines{}, ""
	case err != nil:
		return model.Baselines{}, file + " could not be read at the merge base: " + err.Error()
	}
	held, err := project.ParseBaselines(file+" at the merge base", data)
	if err != nil {
		return model.Baselines{}, err.Error()
	}
	return held, ""
}
