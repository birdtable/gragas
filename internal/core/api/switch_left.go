package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// leftSeveral is, for a pin of several rulebooks, the move of the entry at, and
// the project as that rulebook alone sees it, which the lock has to hold. For a
// pin of one it is nil and l.
func leftSeveral(l project.Loaded, at int) (*severalMove, project.Loaded, error) {
	if len(l.Pin.More) == 0 {
		return nil, l, nil
	}
	several := &severalMove{whole: l, at: at}
	if l = several.view(); len(l.Records.Lock.LockedBooks()) == 0 {
		return nil, l, refusedUpgrade(toType(statusLine), "the lock holds no release of %s, which %s lists: a switch needs every rulebook locked", l.Pin.Rulebook, l.PinPath)
	}
	return several, l, nil
}

// leftNamed reads the packages' pins of the whole project under book, and
// refuses the switch while a line of level is for the rulebook l leaves.
func leftNamed(ctx context.Context, r upgradeRead, l project.Loaded, book model.Book, came string) ([]project.PackagePin, error) {
	whole := l
	if r.several != nil {
		whole = r.several.whole
	}
	packages, err := packagePins(ctx, r, whole, book)
	if err != nil {
		return nil, err
	}
	whole.Packages = packages
	return packages, leftBookStop(r, whole, l.Pin.Rulebook, came)
}

// switchEnding is how a switch that read err ends, as an upgrade ends: nothing
// for nil, a refusal and that it is one for a stop, and err itself otherwise.
func switchEnding(err error) (*model.Refusal, bool, error) { return upgradeEnding(err) }
