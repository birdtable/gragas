package coreapi

// Where a cell's checker code is read from, and the checker whose files are
// not there.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrNoCheckerFiles is a checker a rulebook kept in tables declares, and a
// binding names, with no file where its row declares it.
var ErrNoCheckerFiles = errors.New("a checker's files are not there")

// checkerHome is the folder whose checkers/ holds the rulebook's checker code:
// the repository's root for one kept in tables, whose rows declare it there,
// and else dir, the rulebook's own folder.
func (r BookReport) checkerHome(root, dir model.Root) model.Root {
	if r.tables {
		return root
	}
	return dir
}

// unfoundChecker refuses, by name, the first checker of code that a rulebook
// kept in tables declares as its own and no file was found for. One a row takes
// from another rulebook has its files there.
func (r BookReport) unfoundChecker(code map[string]model.Digest) error {
	if !r.tables {
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(code)) {
		own := slices.ContainsFunc(r.Checkers, func(c model.Checker) bool { return c.Name == name && c.From == "" })
		if own && code[name] == proof.NoCheckerCode() {
			at := model.CheckersDir + "/" + model.ShownApart(name) + "/"
			return fmt.Errorf("%w: a binding names the checker %s, and %s at the repository's root holds no file; put its files there, or take the checker out of the rulebook",
				ErrNoCheckerFiles, model.ShownApart(name), at)
		}
	}
	return nil
}

// keyFound is key for a run: a checker with no file is refused.
func (w proveWriting) keyFound(ctx context.Context, dir model.Root, refOf map[string]model.PluginRef, jobs []proof.Job) error {
	code, err := w.key(ctx, dir, refOf, jobs)
	if err != nil {
		return err
	}
	if err := w.rep.unfoundChecker(code); err != nil {
		return err
	}
	return markAtBase(ctx, w.p, w.ask.Root, w.rep.say, jobs)
}

// unfoundBindings are the bindings, by text, that name a checker
// unfoundChecker refuses. prove makes no proof of one, so a cell it holds is
// stale, whatever it was keyed by.
func (r BookReport) unfoundBindings(tree port.Tree, root model.Root) (map[string]bool, error) {
	if !r.tables {
		return nil, nil
	}
	out := map[string]bool{}
	for _, rule := range r.Book.Rules {
		for _, b := range rule.Bindings {
			if b.Checker == "" {
				continue
			}
			// the listing alone: check and release read no checker's bytes where
			// nothing is proven
			none, err := proof.NoCheckerFile(r.say, tree, root, b.Checker)
			if err != nil {
				return nil, fmt.Errorf("read the checkers' code: %w", err)
			}
			if none && r.unfoundChecker(map[string]model.Digest{b.Checker: proof.NoCheckerCode()}) != nil {
				out[proof.BindingText(b.Ref(rule.ID))] = true
			}
		}
	}
	return out, nil
}
