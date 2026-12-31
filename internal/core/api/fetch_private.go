package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// holdReasons holds back in got the reason of each withdrawal that is a text of
// a private rulebook, where the pin of the project around start does not say
// private. A release that cannot be asked whether it is private is taken for
// one.
func holdReasons(ctx context.Context, p port.Ports, start, pinFile string, rs Releases, got *model.Fetch) {
	l, err := loadLocked(ctx, p, port.Readers{Medium: p.Medium, Remote: p.Remote}, "", start, pinFile)
	if err == nil && l.Pin.Private {
		return
	}
	for i := -1; i < len(got.Further); i++ {
		f := got
		if i >= 0 {
			f = &got.Further[i]
		}
		if f.Withdrawn == nil || f.Withdrawn.Release == nil {
			continue
		}
		at := l
		if err == nil && len(l.Pin.More) > 0 {
			at = l.Of(i + 1)
		}
		if err != nil || !saysPublic(ctx, p, at, rs) {
			f.Withdrawn.Release.Reason = model.HeldText
		}
	}
}

// saysPublic is whether the rulebook of the release l holds does not say
// private: false too where its copy or its rulebook.json cannot be read.
func saysPublic(ctx context.Context, p port.Ports, l project.Loaded, rs Releases) bool {
	rs.Fetch = false
	held, err := heldCopy(ctx, p, rs, lockedPin(l, rs.Say))
	if err != nil {
		return false
	}
	data, err := p.Tree.ReadWithin(held.Root, release.RulebookTable, contract.MaxDocument, port.AnyName)
	return err == nil && tableSaysPublic(data)
}
