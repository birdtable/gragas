package conflicts_test

import (
	"context"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Prove is a method of kit.Session this package does not draw through.
func (s *session) Prove(context.Context, kit.Cmd, model.ProveRequest) int { return 0 }
