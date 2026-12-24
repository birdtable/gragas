package coreapi

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// ownersSinceBase marks each owner that is not the merge base's, for the
// listing, and finds each such folder: it gives more than one file, so it
// holds no run green until the base has it. One file for another does not.
func ownersSinceBase(ctx context.Context, l project.Loaded, ask ProjectAsk, held []audit.Owned, names *format.Names) (marked []audit.Owned, findings []model.GateFinding, open []model.NotChecked) {
	if len(held) == 0 {
		return held, nil, nil
	}
	show := maskedShown(names)
	file := path.Join(l.Folder, ask.Files.Owners)
	unchecked := func(why string) ([]audit.Owned, []model.GateFinding, []model.NotChecked) {
		return held, nil, []model.NotChecked{{Msg: "whether an owner is new or changed since the merge base was not checked: " + why}}
	}
	data, why, _, linked := fileAtBase(ctx, l, file, ask)
	switch {
	case linked != "":
		return unchecked(show(linked) + " is a symbolic link at the merge base")
	case why != "":
		return unchecked(why)
	}
	var was []model.PlacedOwner
	if data != nil {
		old, err := project.ParseOwners(file+" at the merge base", data)
		if err != nil {
			return unchecked(refusedAtBase(names, err))
		}
		was = old.Owners
	}
	h, base, why := mergeBase(ctx, l, ask)
	if why != "" {
		return unchecked(why)
	}
	marked = slices.Clone(held)
	files := sync.OnceValues(func() ([]model.Entry, error) { return h.Files(ctx, l.Root, base) })
	for i, o := range marked {
		since, err := sinceLine(o, was, files, show)
		if err != nil {
			open = append(open, model.NotChecked{Msg: "whether an owner is new or changed since the merge base was not checked: the files there could not be listed: " + show(err.Error())})
			continue
		}
		if since == "" {
			continue
		}
		marked[i].Since = since
		if o.Folder {
			findings = append(findings, ruleFinding(o.Rule, gateFinding(model.GateToolConfig, "owner "+show(o.Rule)+" "+show(o.Key), file, 0,
				show(o.Rule)+" ("+show(o.Key)+"): the owner "+show(o.Named)+" is a folder"+since,
				"land the line on the base branch first, or name the one file in "+file)))
		}
	}
	return marked, findings, open
}

// sinceLine is what the listing says of o beside the owners file of the merge
// base, was: "" where its line gives no more than it did there. files lists the
// merge base's.
func sinceLine(o audit.Owned, was []model.PlacedOwner, files func() ([]model.Entry, error), show func(string) string) (string, error) {
	j := slices.IndexFunc(was, func(w model.PlacedOwner) bool { return w.Rule == o.Rule && w.Key == o.Key })
	switch {
	case j < 0:
		return ", new since the merge base", nil
	case was[j].At != o.Named:
		return ", was " + show(was[j].At) + " at the merge base", nil
	case !o.Folder:
		return "", nil
	}
	// The same line gives no more only where the base already held a folder
	// there, which a file inside it proves.
	tree, err := files()
	if err != nil || slices.ContainsFunc(tree, func(e model.Entry) bool { return strings.HasPrefix(e.Path, o.At+"/") }) {
		return "", err
	}
	return ", was no folder at the merge base", nil
}
