package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

// refusalOf is a first reading's error as the change answers it: a refusal of
// the lifecycle context with its word (refused when it names none) and hint,
// or the error itself.
func refusalOf(err error) (*model.Refusal, bool, error) {
	ref, ok := errors.AsType[*lifecycle.Refusal](err)
	if !ok {
		return nil, false, err
	}
	w := ref.Word
	if w == "" {
		w = model.Refused
	}
	r, nerr := model.NewRefusal(w, ref.Msg, nil, ref.Hint)
	if nerr != nil {
		nerr = fmt.Errorf("make the refusal: %w", nerr)
	}
	return &r, true, nerr
}
