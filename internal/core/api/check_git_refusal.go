package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// gitRefusal is err as the refusal check ends on, when it is one: git's own
// not ready or refused, which names what to set, a base ref the repository
// does not have, or one with no one merge base with HEAD.
func gitRefusal(err error, ref string) (*model.Refusal, bool) {
	if err == nil {
		return nil, false
	}
	if r, ok := AsRefusal(err); ok {
		return r, true
	}
	var why, hint string
	switch {
	case errors.Is(err, port.ErrNoRev):
		why, hint = "there is no merge base of "+ref+" and HEAD to hold the history to: "+err.Error(), "git fetch origin, or set "+BaseRefKey+" to a ref this clone has, then gragas check again"
	case errors.Is(err, port.ErrNoBase):
		why, hint = "the base ref "+ref+" and HEAD have no one merge base: "+err.Error(), "set "+BaseRefKey+" to the branch this one was made from"
	default:
		return nil, false
	}
	out, nerr := model.NewRefusal(model.NotReady, why, nil, hint)
	return &out, nerr == nil
}
