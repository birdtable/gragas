package git

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// slotTreeOf is a commit's full name, written peeled to the tree it holds.
func slotTreeOf(say func(string) string) gitrun.Kind {
	return gitrun.NewKind("commit's tree", func(s string) error { _, err := parseOID(say, s); return err },
		func(s string) string { return s + "^{tree}" })
}

// verbTree is the full name of the tree a commit holds.
func verbTree(say func(string) string) verb {
	commit := slotTreeOf(say)
	return verb{v: gitrun.Verb{Name: "resolve-tree",
		Args: append(words("rev-parse", "--verify", "-q", "--end-of-options"), gitrun.Slot(commit)),
		Max:  maxStdout, Objects: true}, kinds: []gitrun.Kind{commit}}
}

// HeadTree answers HEAD's commit and tree, how many changes of tracked files
// git counts beside them, and the untracked files it does not ignore. The
// counts and the list are gitrun's Status and Untracked: no hook, no fsmonitor
// and no filter of the repository's own runs, and no index is written. HEAD is
// read before and after them, and one that moved is not ready, since the
// answers may then be of two commits. A root below the top of its repository
// is not ready, as Files' is. A file git ignores, and one its index marks as
// unchanged or left out of the work tree, is not in the answer.
func (g *Git) HeadTree(ctx context.Context, root model.Root) (model.HeadTree, error) {
	dir, err := dirOf(root)
	if err != nil {
		return model.HeadTree{}, err
	}
	head, err := parseRev("HEAD")
	if err != nil {
		return model.HeadTree{}, err
	}
	r, err := g.runner(ctx)
	if err != nil {
		return model.HeadTree{}, err
	}
	if out, err := g.run(ctx, dir, verbPrefix(), input{}); err != nil {
		return model.HeadTree{}, g.answer("git rev-parse --show-prefix failed", err)
	} else if string(out) != "\n" {
		return model.HeadTree{}, belowTop()
	}
	before, err := g.resolve(ctx, dir, head)
	if err != nil {
		return model.HeadTree{}, err
	}
	st, err := r.Status(ctx, dir)
	if err != nil {
		return model.HeadTree{}, g.statusAnswer(err)
	}
	untracked, err := r.Untracked(ctx, dir)
	if err != nil {
		return model.HeadTree{}, g.answer("git ls-files failed", err)
	}
	after, err := g.resolve(ctx, dir, head)
	if err != nil {
		return model.HeadTree{}, err
	}
	if before.text != after.text {
		return model.HeadTree{}, notReady("HEAD moved while the work tree was read", "run it again when nothing else commits or checks out here")
	}
	out, err := g.run(ctx, dir, verbTree(g.cfg.Say), input{}, before)
	if err != nil {
		return model.HeadTree{}, g.answer("git rev-parse failed", err)
	}
	tree, err := parseOIDLine(g.cfg.Say, out)
	if err != nil {
		return model.HeadTree{}, g.failed("git rev-parse printed what it does not print", err)
	}
	slices.Sort(untracked)
	return model.HeadTree{Commit: before.text, Tree: tree.text, Changes: st.Staged + st.Changed + st.Unmerged, Untracked: untracked}, nil
}

// statusAnswer is answer, with this adapter's sentence for a filter of the
// repository's own: git lfs install --local writes one, as a checkout step
// that is told to fetch those files does.
func (g *Git) statusAnswer(err error) error {
	if nr, ok := errors.AsType[*gitrun.NotReady](err); ok && nr.Reason == gitrun.FilterConfig {
		return notReady("the repository's own git configuration sets "+clip(g.cfg.Say, []byte(nr.Found))+", a program git would run to compare its files",
			"take the setting out of the repository's configuration; for Git LFS in CI, take lfs: true off the checkout step and run git lfs install and git lfs pull as a step of the job")
	}
	return g.answer("git status failed", err)
}
