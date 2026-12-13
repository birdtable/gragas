package conflicts_test

import (
	"context"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Release is a method of kit.Session this package does not draw through.
func (s *session) Release(context.Context, kit.Cmd, model.ReleaseRequest) int { return 0 }

// ReleaseTag is a method of kit.Session this package does not draw through.
func (s *session) ReleaseTag(context.Context, kit.Cmd, string) int { return 0 }
