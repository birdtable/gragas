package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/port"
)

// histories reads the gate's two histories at file: the merge base's, which
// the branch's lines must keep, and the base ref's tip's, where a restart made
// since the merge base shows (a branch made before a restart).
func histories(ctx context.Context, p port.Ports, ask CheckAsk, at port.Tree, file string, in *release.GateIn) error {
	var err error
	if in.BaseHistory, err = readOr(at, ask.Root, file); err != nil {
		return err
	}
	tip, err := newRevTree(ctx, p.Tree, p.History, ask.Root, ask.BaseRef, false)
	if err != nil {
		return err
	}
	in.TipRef, in.Said = ask.BaseRef, saidCommand
	in.TipHistory, err = readOr(tip, ask.Root, file)
	return err
}
