package contract_test

import (
	"context"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Preset is the one method of kit.Session this package does not draw through.
func (s *session) Preset(context.Context, kit.Cmd, bool) int { return 0 }

func (s *session) WouldChange(context.Context, kit.Cmd) int { return 0 }
func (s *session) Switch(context.Context, kit.Cmd, model.SwitchRulebook, string) int {
	return 0
}
