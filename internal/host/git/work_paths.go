package git

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// verbWorkPaths lists the paths the index holds below the folder git runs in,
// with no say of the account's configuration. The untracked files are
// gitrun's Untracked, which makes a folder git cannot open a failure and no
// short list.
func verbWorkPaths() verb {
	return verb{v: gitrun.Verb{Name: "work-paths", Args: words("ls-files", "-z", "--cached"),
		Max: maxListing, NoAccount: true}}
}

// WorkPaths answers the path from root of every file below root that the
// index holds or that is untracked and not ignored, sorted, each once. root
// may be a folder of its repository, and HEAD may name no commit yet. An
// untracked repository inside is one path that ends in a slash, and no
// submodule is read.
func (g *Git) WorkPaths(ctx context.Context, root model.Root) ([]string, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	out, err := g.run(ctx, dir, verbWorkPaths(), input{})
	if err != nil {
		return nil, g.answer("git ls-files failed", err)
	}
	paths, err := r.Untracked(ctx, dir)
	if err != nil {
		return nil, g.answer("git ls-files failed", err)
	}
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}
