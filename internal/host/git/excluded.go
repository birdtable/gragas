package git

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/go-gitrun/gitrun"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
)

// Excluded answers the files of the index below folder ("" for the whole of
// root) that git takes patterns, the text of an ignore file of folder, to
// leave out, each by its path from root. gitrun's Excluded matches them in a
// repository of the run's own: the project's repository is not written, and
// its config has no say in the match.
//
// With fold, ASCII letters of either case are alike, and no other letter is.
// Without fold the case is exact. Every file behind a matched path is
// answered.
func (g *Git) Excluded(ctx context.Context, root model.Root, folder string, patterns []byte, fold bool) ([]string, error) {
	out, err := g.ExcludedEach(ctx, root, folder, [][]byte{patterns}, fold)
	if err != nil {
		return nil, err
	}
	if out[0].Unwritable {
		return nil, g.failed("the patterns cannot be matched as asked",
			errors.New("a range that cannot be written without case"))
	}
	return out[0].Files, nil
}

// ExcludedEach is Excluded for each of texts, the files listed and set into
// one index once, and nothing carried from a text to the next. A text that
// cannot be written without case is answered Unwritable. An error is for
// every text.
func (g *Git) ExcludedEach(ctx context.Context, root model.Root, folder string, texts [][]byte, fold bool) (_ []model.Match, err error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	if folder != "" {
		if err := checkPath(g.cfg.Say, folder); err != nil {
			return nil, err
		}
	}
	r, w, err := g.runnerIn(ctx, "the patterns' folder could not be made", hosttrust.WorkTree(dir))
	if err != nil {
		return nil, err
	}
	defer g.done(w, &err)
	matches, err := r.Excluded(ctx, dir, folder, texts, fold)
	if err != nil {
		return nil, g.unmatched(err, fold)
	}
	out := make([]model.Match, len(matches))
	for i, m := range matches {
		out[i] = model.Match{Files: m.Files, Unwritable: m.Unwritable}
	}
	return out, nil
}

// unmatched is err of gitrun's Excluded in this adapter's words. gitrun's own
// name a path as the index holds it, so the two that do are said anew: a path
// git did not take, masked and cut, and a file and a folder of one name, which
// is gitrun's ErrValue of a match with fold, with no path. By exact case an
// ErrValue is something else, and that reason is not given.
func (g *Git) unmatched(err error, fold bool) error {
	if not, ok := errors.AsType[*gitrun.NotTaken](err); ok {
		return g.failed("files could not be matched against the patterns",
			&notTaken{count: not.Count, first: clip(g.cfg.Say, []byte(not.First))})
	}
	if fold && errors.Is(err, gitrun.ErrValue) {
		return g.failed("the patterns cannot be matched with letters of either case alike",
			errors.New("the index holds a file and a folder whose names differ by case alone"))
	}
	return g.answer("the files could not be matched against the patterns", err)
}

// notTaken is the cause of a question left unanswered because git did not take
// the paths of count files; first is the first of them, masked and cut.
type notTaken struct {
	count int
	first string
}

func (e *notTaken) Error() string {
	return fmt.Sprintf("git did not take %d of them, the first %q", e.count, e.first)
}

// PathNotTaken is the first path, for a caller that says its own way out.
func (e *notTaken) PathNotTaken() string { return e.first }
