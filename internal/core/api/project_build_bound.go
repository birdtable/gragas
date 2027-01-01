package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// The rules a tool is bound to.

// boundTo are the active and trial rules of book that bind tool below the last
// rung at one of targets, or at any target where targets is nil.
func boundTo(book model.Book, tool string, targets []plugin.Target) []model.Rule {
	var out []model.Rule
	for _, r := range book.Rules {
		if (r.Status == model.Active || r.Status == model.Trial) && slices.ContainsFunc(r.Bindings, func(b model.Binding) bool {
			return b.Tool == tool && b.Rung < model.MaxRung && b.Key != "" &&
				(targets == nil || slices.Contains(targets, plugin.Target(b.Target)))
		}) {
			out = append(out, r)
		}
	}
	return out
}
