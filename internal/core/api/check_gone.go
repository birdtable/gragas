package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// checkGone is check in a working folder with no one rulebook (missing is
// ErrNoBook or ErrTwoBooks) and a base ref named: missing itself, the old
// check's, when the merge base holds no one rulebook either; a gate finding
// when it holds one; not ready when the merge base cannot be found.
func checkGone(ctx context.Context, p port.Ports, ask CheckAsk, missing error) (model.RulebookCheck, *model.Refusal, error) {
	out := model.RulebookCheck{BaseRef: ask.BaseRef, Unavailable: release.NotAvailable()}
	h, err := ask.OpenHistory()
	if r, ok := AsRefusal(err); ok {
		return out, r, nil
	}
	if err != nil {
		return out, nil, err
	}
	base, err := h.Base(ctx, ask.Root, ask.BaseRef, "HEAD")
	if r, ok := gitRefusal(err, ask.BaseRef); ok {
		return out, r, nil
	}
	if err != nil {
		return out, nil, err
	}
	at, err := newRevTree(ctx, p.Tree, h, ask.Root, base, false)
	if err != nil {
		return out, nil, err
	}
	book, err := findBook(at, ask.Root)
	switch {
	case noOneBook(err):
		return model.RulebookCheck{}, nil, missing
	case err != nil && !errors.Is(err, ErrOldForm):
		return out, nil, fmt.Errorf("the merge base's rulebook could not be found: %w", err)
	}
	out.Base = base
	out.Gate = release.Gate(release.GateIn{Gone: "the working folder " + holds(missing), GoneFile: book.identity(), Say: SayBeforeCut(p.Owned, ask.NamesFile)})
	// read here alone: a folder that never held a rulebook ends as before
	names, notice, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return out, nil, err
	}
	if notice != "" {
		out.Validation.Notices = append(out.Validation.Notices, model.Notice{Msg: notice})
	}
	maskBook(names, &out)
	return out, nil, ctx.Err()
}

// noOneBook says err is a folder or a tree with no rulebook.json, or more
// than one.
func noOneBook(err error) bool {
	return errors.Is(err, ErrNoBook) || errors.Is(err, ErrTwoBooks)
}

// holds says what a folder whose rulebook err could not find holds.
func holds(err error) string {
	if errors.Is(err, errBothForms) {
		return "holds the rulebook in both forms"
	}
	if errors.Is(err, ErrTwoBooks) {
		return "holds more than one " + format.RulebookFile
	}
	return "holds no " + format.RulebookFile
}
