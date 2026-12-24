package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The project's file sets against the ones the merge base declared: a set may
// be added or tightened, and one taken out or loosened is a finding.

// layoutBaseChecks adds to out each set of the project's layout file at the
// merge base that the file no longer declares as strictly. The base is read
// where the project has no file now too, since taking the file out takes every
// set out. A base file that is there and cannot be compared is always a not-checked
// line; with no base ref it is one for a project with a layout file.
func layoutBaseChecks(ctx context.Context, l project.Loaded, rules baseRules, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	if ask.Files.Layout == "" {
		return out
	}
	file := path.Join(l.Folder, ask.Files.Layout)
	show := func(s string) string { return setShown(rules.list, s) }
	base, why, there, linked := layoutAtBase(ctx, l, file, rules.list, ask)
	switch {
	case linked != "":
		out.Findings = append(out.Findings, gateFinding(model.GateTrackedFiles, "layout sets", file, 0,
			show(linked)+" is a symbolic link at the merge base, so no set was compared",
			"put the file itself there on the base branch, with no link on its path"))
	case why != "" && (there || l.Records.Layout != nil):
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether a file set was loosened since the merge base was not checked: " + maskName(rules.list, why)})
	}
	var now []model.FolderSet
	if l.Records.Layout != nil {
		now = l.Records.Layout.Sets
	}
	for _, was := range base.Sets {
		// a set the base refused was held by nothing
		if audit.JudgedSet(was) != nil {
			continue
		}
		lost := loosened(was, now)
		if lost == "" {
			continue
		}
		if !rules.inForce(l, was.Rule) {
			out.NotChecked = append(out.NotChecked, wentOut("a file set", show(was.Rule), "taken out or loosened"))
			continue
		}
		out.Findings = append(out.Findings, gateFinding(model.GateTrackedFiles, "layout set "+show(was.Rule)+" "+show(was.In), file, 0,
			show(was.Rule)+" (gragas layout): weaker than at the merge base: the set of "+show(was.In)+" "+model.Shown(maskName(rules.list, lost)),
			"write the set in "+file+" as the merge base has it"))
	}
	return out
}

// loosened is how the sets now fall short of was, "" when one of them holds all
// it held.
func loosened(was model.FolderSet, now []model.FolderSet) string {
	short := "is gone"
	for _, s := range now {
		if s.Rule != was.Rule || s.In != was.In {
			continue
		}
		var missing []string
		for _, n := range was.Holds {
			if !slices.Contains(s.Holds, n) {
				missing = append(missing, audit.Unlogged(n))
			}
		}
		switch {
		case len(missing) > 0:
			short = "no longer holds " + strings.Join(missing, ", ")
		case was.Only && !s.Only:
			short = "no longer says only"
		default:
			return ""
		}
	}
	return short
}

// layoutAtBase reads the layout file as the merge base holds it: no set when
// the base lacks the file, or why it could not be compared, and whether the
// base has it.
func layoutAtBase(ctx context.Context, l project.Loaded, file string, list NameList, ask ProjectAsk) (held model.ProjectLayout, why string, there bool, linked string) {
	data, why, there, linked := fileAtBase(ctx, l, file, ask)
	if data == nil {
		return model.ProjectLayout{}, why, there, linked
	}
	held, err := project.ParseLayout(file+" at the merge base", data)
	switch {
	case err != nil:
		return model.ProjectLayout{}, refusedAtBase(list, err), true, ""
	case len(held.Sets) > audit.MaxFolderSets:
		return model.ProjectLayout{}, fmt.Sprintf("%s at the merge base has more than %d sets", file, audit.MaxFolderSets), true, ""
	}
	return held, "", true, ""
}

// fileAtBase is the bytes of file at the merge base of HEAD and the base ref:
// nil with nothing else said when the base lacks it. there is true where the
// base has something at file that was not read.
func fileAtBase(ctx context.Context, l project.Loaded, file string, ask ProjectAsk) (data []byte, why string, there bool, linked string) {
	h, base, why := mergeBase(ctx, l, ask)
	if why != "" {
		return nil, why, false, ""
	}
	data, err := h.Blob(ctx, l.Root, base, file)
	switch {
	case errors.Is(err, port.ErrLinked):
		return nil, "", true, linkPath(err, file)
	case errors.Is(err, fs.ErrNotExist):
		return nil, "", false, ""
	case err != nil:
		return nil, file + " could not be read at the merge base: " + err.Error(), true, ""
	}
	return data, "", true, ""
}
