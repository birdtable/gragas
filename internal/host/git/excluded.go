package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// patternsFile is the file of a work folder that holds the patterns Excluded
// matches by.
const patternsFile = "patterns"

// verbListExcluded lists the files of the run's own index that the patterns
// of the file match. With fold, letters of either case are alike; the
// repository's own setting has no say.
func verbListExcluded(fold bool) verb {
	return verb{v: gitrun.Verb{Name: "excluded", Args: append(words("-c", "core.ignorecase="+strconv.FormatBool(fold), "ls-files", "-z", "--cached", "--ignored"),
		gitrun.Joined("--exclude-from=", gitrun.Path())),
		Max: maxListing, Objects: true, Index: true}, kinds: []gitrun.Kind{gitrun.Path()}}
}

// Excluded answers the files of the index below folder ("" for the whole of
// root) that git takes patterns, the text of an ignore file of folder, to
// leave out, each by its path from root. Git anchors a pattern at the top of
// an index, so the files are set into an index of the run's own by their
// paths from folder: the repository's index is not written, and no object is.
// With fold, letters of either case are alike.
func (g *Git) Excluded(ctx context.Context, root model.Root, folder string, patterns []byte, fold bool) (_ []string, err error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	prefix := ""
	if folder != "" {
		if err := checkPath(g.cfg.Say, folder); err != nil {
			return nil, err
		}
		prefix = folder + "/"
	}
	files, err := g.Files(ctx, root, "")
	if err != nil {
		return nil, err
	}
	var info bytes.Buffer
	for _, f := range files {
		if rel, below := strings.CutPrefix(f.Path, prefix); below && !f.Submodule {
			info.WriteString("100644 " + f.Object + "\t" + rel + "\x00")
		}
	}
	if info.Len() == 0 {
		return []string{}, nil
	}
	w, err := newWork(g.cfg.Mounts, "", dir)
	if err != nil {
		return nil, g.failed("the patterns' folder could not be made", err)
	}
	defer g.done(w, &err)
	from, err := writePatterns(w, patterns)
	if err != nil {
		return nil, g.failed("the patterns could not be written", err)
	}
	if _, err := g.run(ctx, dir, verbIndexInfo(), input{index: w.index, hooks: w.hooks, stdin: info.Bytes()}); err != nil {
		return nil, g.answer("git update-index failed", err)
	}
	listed, err := g.run(ctx, dir, verbListExcluded(fold), input{index: w.index, hooks: w.hooks}, from)
	if err != nil {
		return nil, g.answer("git ls-files failed", err)
	}
	out := []string{}
	for p := range strings.SplitSeq(string(listed), "\x00") {
		if p != "" {
			out = append(out, prefix+p)
		}
	}
	return out, nil
}

// writePatterns writes patterns into w and answers the file's path.
func writePatterns(w work, patterns []byte) (value, error) {
	top, err := os.OpenRoot(w.dir)
	if err != nil {
		return value{}, fmt.Errorf("open the patterns' folder: %w", err)
	}
	err = top.WriteFile(patternsFile, patterns, 0o600)
	if err = errors.Join(err, top.Close()); err != nil {
		return value{}, fmt.Errorf("write the patterns: %w", err)
	}
	return parsePath(nil, filepath.Join(w.dir, patternsFile))
}
