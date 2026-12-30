package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// What the recorded runs of a project are held to: HEAD's tree with nothing beside it, and the project's own row.

// headTree is the capability a History answers HEAD's tree by.
type headTree interface {
	HeadTree(ctx context.Context, root model.Root) (model.HeadTree, error)
}

// recordedAt is what git says of the project's HEAD, for its recorded runs. The zero value answers nothing.
type recordedAt struct {
	history port.History
	root    model.Root
	head    model.HeadTree
	// files is HEAD's files by path, and nil where git gave no whole answer.
	files map[string]model.Entry
	// base is the merge base's commit, and noBase why there is none.
	base, noBase string
}

// notHeads is why no run here is one of HEAD's tree alone, and what mends it. Both are empty where nothing is.
type notHeads struct{ why, fix string }

// readRecordedAt asks git once for what every run is held to. Its error is why no run can be judged, and refused is
// why every run here is refused: something stands beside HEAD's tree, or git tracks a file of the runs' own folder.
func readRecordedAt(ctx context.Context, l project.Loaded, ask ProjectAsk) (at recordedAt, refused notHeads, err error) {
	if ask.OpenHistory == nil {
		return at, refused, errors.New("this build reads no git history")
	}
	h, err := ask.OpenHistory()
	if err != nil {
		return at, refused, err
	}
	asked, ok := h.(headTree)
	if !ok {
		return at, refused, errors.New("this build does not read HEAD's tree")
	}
	at = recordedAt{history: h, root: l.Root}
	if at.head, err = asked.HeadTree(ctx, l.Root); err != nil {
		return at, refused, fmt.Errorf("read HEAD's tree: %w", err)
	}
	// by the commit's own name, so a HEAD that moves meanwhile changes nothing here
	files, err := h.Files(ctx, l.Root, at.head.Commit)
	if err != nil {
		return at, refused, err
	}
	staged, err := h.Files(ctx, l.Root, "")
	if err != nil {
		return at, refused, err
	}
	at.files = make(map[string]model.Entry, len(files))
	for _, f := range files {
		at.files[f.Path] = f
	}
	_, at.base, at.noBase = mergeBase(ctx, l, ask)
	return at, beside(at.head, slices.Concat(files, staged), runsOf(l.Folder)), nil
}

// runsOf is the folder of the project's recorded runs, from the repository's root, with a slash at its end.
func runsOf(folder string) string {
	if folder == "" {
		return proof.RunsDir + "/"
	}
	return folder + "/" + proof.RunsDir + "/"
}

// beside is what keeps a run from being one of HEAD's tree alone, and empty where nothing does. runs is the one folder
// whose untracked files are looked past.
func beside(head model.HeadTree, tracked []model.Entry, runs string) notHeads {
	// folded, so a file git tracks under other letters is one of them
	of := strings.Split(strings.TrimSuffix(runs, "/"), "/")
	in := func(p string) bool {
		at := strings.Split(p, "/")
		return len(at) > len(of) && slices.EqualFunc(at[:len(of)], of, strings.EqualFold)
	}
	untracked := untrackedBeside(head, runs)
	switch {
	case slices.ContainsFunc(tracked, func(f model.Entry) bool { return in(f.Path) }):
		return notHeads{"git tracks a file of the folder the recorded runs are in", "take the folder out of git, and have git ignore it"}
	case head.Changes > 0:
		return notHeads{"the work tree is not HEAD's: " + strconv.Itoa(head.Changes) + " changed; git status names them", recordedAgain}
	case untracked > 0:
		return notHeads{"the work tree is not HEAD's: " + strconv.Itoa(untracked) + " untracked; git status names them", recordedAgain}
	}
	return notHeads{}
}

// untrackedBeside is how many untracked files stand outside the folder of the runs.
func untrackedBeside(head model.HeadTree, runs string) int {
	return len(slices.DeleteFunc(slices.Clone(head.Untracked), func(p string) bool { return strings.HasPrefix(p, runs) }))
}

// inTree is whether p is a file of HEAD's tree.
func (at recordedAt) inTree(p string) bool {
	_, ok := at.files[p]
	return ok
}

// changed is every path that differs between the merge base and HEAD, a file that moved as two.
func (at recordedAt) changed(ctx context.Context) ([]string, error) {
	if at.noBase != "" {
		return nil, errors.New(at.noBase)
	}
	was, err := at.history.Files(ctx, at.root, at.base)
	if err != nil {
		return nil, err
	}
	out := []string{} // not nil: nil is a git that did not say
	left := map[string]bool{}
	for _, f := range was {
		left[f.Path] = true
		now, ok := at.files[f.Path]
		if !ok || now.Object != f.Object || now.Exec != f.Exec || now.Link != f.Link {
			out = append(out, f.Path)
		}
	}
	for p := range at.files {
		if !left[p] {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

// named is each file of HEAD's tree that the record names, links left out, with the digest of what git holds. A path
// that is none is left out, so the item naming it is refused by its judge.
// Where they have over proof.MaxCitedTotal bytes together by the sizes the tree lists, none is read and tooLarge says so.
func (c *recordedCheck) named(r *proof.Record) (files []proof.RecordedFile, tooLarge bool, err error) {
	paths := slices.DeleteFunc(r.CitedPaths(), func(p string) bool {
		f, ok := c.files.entries[p]
		return !ok || f.Link
	})
	var sum int64
	for _, p := range paths {
		sum += c.files.entries[p].Size
	}
	if proof.CitedTooLarge(sum) {
		return nil, true, nil
	}
	files, err = c.files.cited(paths)
	return files, false, err
}

// rowFiles is HEAD's tree as the files of a row are read from it: what git holds, and never the work tree.
func (at recordedAt) rowFiles(ctx context.Context, requires port.Dependencies, l project.Loaded) rowFiles {
	return rowFiles{
		entries: at.files, none: "is no file of HEAD's tree", requires: requires, folder: l.Folder,
		blobs: func(paths []string) ([][]byte, error) { return at.history.Blobs(ctx, at.root, at.head.Commit, paths) },
	}
}
