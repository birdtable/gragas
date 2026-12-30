package coreapi

// The rules whose files are meant from the repository's root, in a project that
// lies in a folder of it.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// rootFolder is a folder that is read at the repository's root alone, as
// GitHub reads its workflows: a glob with it names nothing below a project's
// folder.
const rootFolder = ".github"

// fromTheRoot names each rule in scope that has such a glob, in a project below
// its repository's root: its files are not looked at from there, so a must rule
// among them is not judged.
func fromTheRoot(out model.ProjectCheck, l project.Loaded, rules []model.Rule, judged func(model.RuleID) bool) model.ProjectCheck {
	if !belowRoot(l.Folder) {
		return out
	}
	var all, some []string
	for _, r := range rules {
		if !judged(r.ID) {
			continue
		}
		n := 0
		for _, g := range r.Files {
			if slices.Contains(strings.Split(g, "/"), rootFolder) {
				n++
			}
		}
		if n == 0 {
			continue
		}
		if n == len(r.Files) {
			all = append(all, string(r.ID))
		} else {
			some = append(some, string(r.ID))
		}
		if r.Strength == model.Must && !slices.Contains(out.Unread, r.ID) {
			out.Unread = append(out.Unread, r.ID)
		}
	}
	const why = " meant from the repository's root, and this project lies in a folder of it: "
	if len(all) > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Counted: true,
			Msg: "files below " + rootFolder + " are" + why + "not judged: " + strings.Join(all, ", ")})
	}
	if len(some) > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Counted: true,
			Msg: "files below " + rootFolder + " are" + why + "of these rules they are not judged: " + strings.Join(some, ", ")})
	}
	return out
}
