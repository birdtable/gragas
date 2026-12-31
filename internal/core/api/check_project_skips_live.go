package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// liveWaivers are the pin's waivers of the book's rules that are live on the
// check's day, one row a folder: the rule, the folder and the last day, never
// the reason.
func liveWaivers(l project.Loaded, from holdsFrom) []model.WaivedRule {
	out := []model.WaivedRule{}
	for _, s := range l.Pin.Skips {
		known := slices.ContainsFunc(from.book.Rules, func(r model.Rule) bool { return string(r.ID) == s.Rule })
		if !known || s.Lift || s.Until == "" || from.date == "" || s.Until < from.date {
			continue
		}
		folders := s.In
		if len(folders) == 0 {
			folders = []string{"."}
		}
		for _, f := range folders {
			out = append(out, model.WaivedRule{Rule: s.Rule, Path: from.mask(strings.TrimSpace(f)), Until: s.Until})
		}
	}
	return out
}

// orphanedFix is what to do about a line of file that names no rule: write the
// rule's own form, where name is another form of one.
func orphanedFix(rules []model.Rule, name, file string) string {
	if other := project.OtherForm(rules, name); other != "" {
		return "write it " + other + " in " + file
	}
	return "name one the release holds in " + file + ", or take the line out"
}
