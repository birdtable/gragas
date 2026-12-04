package coreapi

// The rule map of a release toward another rulebook (S28, M5-05): the release
// context lays out the rows and judges them, and imports no context; this
// file hands it link's comparison of two rules' bindings (arch.ports.8).

import (
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// ruleMapCompare is link's MapMark as the release's Compare: the bindings of
// the rule left against those of the rule arrived at, each binding's value
// ranked by the plugin of its tool, which rank answers.
func ruleMapCompare(rank func(tool string) link.Rank) release.Compare {
	return func(left, arrived model.Rule) (model.MapMark, bool) {
		return link.MapMark(rank, left.Bindings, arrived.Bindings)
	}
}
