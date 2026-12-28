package git

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// verbWorkPaths lists the index's paths and the untracked files that no
// ignore file of the repository leaves out, below the folder git runs in. The
// account's configuration has no say, so the list is the same on every
// machine that holds the same work tree.
func verbWorkPaths() verb {
	return verb{v: gitrun.Verb{Name: "work-paths", Args: words("ls-files", "-z", "--cached", "--others", "--exclude-standard"),
		Max: maxListing, NoAccount: true}}
}

// WorkPaths answers the path from root of every file below root that the
// index holds or that is untracked and not ignored, sorted, each once. root
// may be a folder of its repository, and HEAD may name no commit yet. An
// untracked repository inside is one path that ends in a slash.
func (g *Git) WorkPaths(ctx context.Context, root model.Root) ([]string, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	out, err := g.run(ctx, dir, verbWorkPaths(), input{})
	if err != nil {
		return nil, g.answer("git ls-files failed", err)
	}
	paths := []string{}
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}
