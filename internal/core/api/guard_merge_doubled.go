package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// renumberedBy is the id of the later of two rules that took one id, as
// the load holds it apart, whose decision or source is entity and whose slug
// rule new made from that id; "" where none is.
func renumberedBy(after model.Book, entity string) string {
	kind, slug, _ := strings.Cut(entity, ":")
	for _, r := range after.Clashed {
		made := strings.ReplaceAll(string(r.ID), ".", "-")
		switch {
		case kind == "decision" && slug == "decide-"+made && r.Reasoning != nil && r.Reasoning.Decision == slug,
			kind == "source" && slug == "own-"+made && slices.ContainsFunc(r.Sources, func(c model.Citation) bool { return c.Ref == slug }):
			return string(r.ID)
		}
	}
	return ""
}
