package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/model"
)

// said puts into s what the plan and the run say beside the files: the lines a
// person changes by hand, and the places the target leaves open.
func (w switchWrite) said(ctx context.Context, got upgradeGot, s *switching) error {
	r, l := w.r, w.r.l
	var err error
	scopes := packageScopes(ctx, r.p, l, r.ask, got.to.book())
	s.runLines, err = upgradedRunLines(r.p.Tree, got.to, scopes, func(tool string) bool { return w.off[tool] || w.waits[tool] }, r.say)
	if err != nil {
		return refusedOver(err, advise(r.maintainer("to mend release "+got.to.pin.version)), "release %s of %s: %v", got.to.pin.version, got.to.pin.rulebook, err)
	}
	moved := r.moved()
	got.in.From, got.in.To = w.left.Pin.Version+" of "+w.left.Pin.Rulebook, moved.Version+" of "+moved.Rulebook
	if s.moved, err = w.movedLines(ctx, got, model.ProjectWiring{}); err != nil {
		return err
	}
	opened, err := openedSection(got.from.book(), got.to.book(), l.Pin, r.say)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	if len(opened.Lines) > 0 {
		s.places = []model.Section{opened}
	}
	s.places = append(s.places, waitSections(w.held, r.say)...)
	return nil
}
