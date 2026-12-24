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
	"github.com/birdtable/gragas/internal/digest"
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
	// files is HEAD's files by path.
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
	at = recordedAt{history: h, root: l.Root, files: map[string]model.Entry{}}
	if at.head, err = asked.HeadTree(ctx, l.Root); err != nil {
		return at, refused, fmt.Errorf("read HEAD's tree: %w", err)
	}
	// by the commit's own name, so a HEAD that moves meanwhile changes nothing here
	files, err := h.Files(ctx, l.Root, at.head.Commit)
	if err != nil {
		return at, refused, err
	}
	for _, f := range files {
		at.files[f.Path] = f
	}
	staged, err := h.Files(ctx, l.Root, "")
	if err != nil {
		return at, refused, err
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

// cited is each path as a file of HEAD's tree, with the digest of what git holds and never of the work tree. A path
// that is no file there, or is a link, is refused by its name.
func (at recordedAt) cited(ctx context.Context, paths []string) ([]proof.RecordedFile, error) {
	for _, p := range paths {
		switch f, ok := at.files[p]; {
		case !ok:
			return nil, &notCited{p, "is no file of HEAD's tree"}
		case f.Link:
			return nil, &notCited{p, "is a link"}
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	blobs, err := at.history.Blobs(ctx, at.root, at.head.Commit, paths)
	if err != nil {
		return nil, err
	}
	out := make([]proof.RecordedFile, len(paths))
	for i, p := range paths {
		out[i] = proof.RecordedFile{Path: p, Digest: digest.Prefixed(blobs[i])}
	}
	return out, nil
}

// notCited is a path of the project's row that no run can be held to. The path is the project's own text: it is said
// through the masks and quoted.
type notCited struct{ path, why string }

func (e *notCited) Error() string { return "a file the row names " + e.why }

// facts is what the project's row says for its judge, whole, or the reason it is not. Where the judge reads what git
// counts as changed, that is asked too.
func (at recordedAt) facts(ctx context.Context, judge string, r *model.HeldRecorded) (proof.RecordFacts, error) {
	var out proof.RecordFacts
	if judge == "selection" {
		changed, err := at.changed(ctx)
		if err != nil {
			return out, err
		}
		out.Changed = changed
	}
	if r == nil {
		return out, nil
	}
	out.Floors, out.Minimums = r.Floors, r.Minimums
	var err error
	if out.Migrations, err = at.cited(ctx, r.Migrations); err != nil {
		return out, err
	}
	for _, q := range model.SchemaQueries() {
		if r.Queries[q] == "" {
			continue
		}
		file, err := at.cited(ctx, []string{r.Queries[q]})
		if err != nil {
			return out, err
		}
		if out.Queries == nil {
			out.Queries = map[string]string{}
		}
		out.Queries[q] = file[0].Digest
	}
	if r.Workload != "" {
		file, err := at.cited(ctx, []string{r.Workload})
		if err != nil {
			return out, err
		}
		out.Workload = &file[0]
	}
	return out, nil
}
