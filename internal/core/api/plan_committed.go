package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// committed is the pin at pinPath as HEAD has it.
func (pl *planner) committed(ctx context.Context, root model.Root, pinPath string) (model.Pin, error) {
	if pl.ask.OpenHistory == nil {
		return model.Pin{}, errors.New("this build reads no git history")
	}
	h, err := pl.ask.OpenHistory()
	if err != nil {
		return model.Pin{}, fmt.Errorf("open the git history: %w", err)
	}
	commit, err := h.Base(ctx, root, "HEAD", "HEAD")
	if err != nil {
		return model.Pin{}, fmt.Errorf("find HEAD: %w", err)
	}
	data, err := h.Blob(ctx, root, commit, pinPath)
	if err != nil {
		return model.Pin{}, fmt.Errorf("read the pin at HEAD: %w", err)
	}
	pin, err := project.ParsePin(pl.p.FileNames, pinPath, data)
	if err != nil {
		return model.Pin{}, fmt.Errorf("read the pin at HEAD: %w", err)
	}
	return pin, nil
}
