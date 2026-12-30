package coreapi

// The folders the pin names as holding renderings that aren't the project's
// own, as test data, which check leaves out: said in one row, a finding when
// one is new since the merge base and gives no reason, and a pin refused when
// one is a link or lies below one.

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// leftOut says whether file is below a folder the pin leaves out.
func (a renderingAsk) leftOut(file string) bool {
	return slices.ContainsFunc(a.left, func(folder string) bool { return strings.HasPrefix(file, folder+"/") })
}

// byItsName is whether the folder at is in repo under that name byte for byte, on
// a disk that takes another case of it too, and whether it, or a folder on the
// way to it, is a link.
func byItsName(repo fs.FS, at string) (there, linked bool) {
	dir := "."
	for step := range strings.SplitSeq(at, "/") {
		entries, err := fs.ReadDir(repo, dir)
		if err != nil {
			return false, false
		}
		i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == step })
		if i < 0 {
			return false, false
		}
		if entries[i].Type()&fs.ModeSymlink != 0 {
			return true, true
		}
		dir = path.Join(dir, step)
	}
	return true, false
}

// leftThere is whether each folder the pin leaves out is there, and refuses
// the pin when one is a link or lies below one.
func leftThere(repo fs.FS, l project.Loaded, a renderingAsk) ([]bool, error) {
	there := make([]bool, len(l.Pin.NotOurRenderings))
	for i, e := range l.Pin.NotOurRenderings {
		found, linked := byItsName(repo, path.Join(l.Folder, e.Folder))
		if linked {
			return nil, &project.PinError{Path: l.PinPath, Msg: a.shown(e.Folder + " in not_our_renderings is a symbolic link or lies below one: name the folder itself, or take the entry out")}
		}
		there[i] = found
	}
	return there, nil
}

// leaveOut sets the folders a's walk passes over and adds to out the row that
// names them, and what comparing them with the merge base's pin found.
func leaveOut(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, a *renderingAsk, out *model.ProjectCheck) error {
	if len(l.Pin.NotOurRenderings) == 0 {
		return nil
	}
	repo, err := p.Tree.FS(a.root)
	if err != nil {
		return fmt.Errorf("open the folder to read: %w", err)
	}
	there, err := leftThere(repo, l, *a)
	if err != nil {
		return err
	}
	was, compared, why := leftAtBase(ctx, l, ask)
	if why != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: a.shown("whether a folder of not_our_renderings is new since the merge base was not checked: " + why)})
	}
	said := make([]string, 0, len(l.Pin.NotOurRenderings))
	for i, e := range l.Pin.NotOurRenderings {
		at := path.Join(l.Folder, e.Folder)
		isNew := compared && !slices.ContainsFunc(was, func(b model.NotOurRendering) bool {
			return e.Folder == b.Folder || strings.HasPrefix(e.Folder, b.Folder+"/")
		})
		var notes []string
		if there[i] {
			a.left = append(a.left, at)
		}
		if !there[i] || !holdsExport(repo, at) {
			notes = append(notes, "holds no manifest")
		}
		if isNew && e.Reason != "" {
			notes = append(notes, "new since the merge base: "+e.Reason)
		}
		if isNew && e.Reason == "" {
			out.Findings = append(out.Findings, gateFinding(model.GateRenderingLeftOut, a.shown("not_our_renderings "+e.Folder), a.shown(l.PinPath), 0,
				a.shown(e.Folder+" is left out of the check of exports since the merge base, and no reason says why"),
				a.shown("write the entry's reason in "+l.PinPath+", or take the entry out")))
		}
		one := e.Folder
		if len(notes) > 0 {
			one += " (" + strings.Join(notes, "; ") + ")"
		}
		said = append(said, one)
	}
	out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: a.shown("the exports below the folders the pin names in not_our_renderings were not judged: " + strings.Join(said, ", "))})
	return nil
}

// leftAtBase is the folders the pin at the merge base leaves out, and whether
// they could be compared: why says why not. A base with no pin left none out.
func leftAtBase(ctx context.Context, l project.Loaded, ask ProjectAsk) (was []model.NotOurRendering, compared bool, why string) {
	data, why, _, linked := fileAtBase(ctx, l, l.PinPath, ask)
	switch {
	case linked != "":
		return nil, false, linked + " is a symbolic link at the merge base"
	case why != "":
		return nil, false, why
	case data == nil:
		return nil, true, ""
	}
	was, err := project.PinNotOurRenderings(data)
	if err != nil {
		return nil, false, l.PinPath + " at the merge base " + err.Error()
	}
	return was, true, ""
}
