package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// atReport says whether rule is at report in every folder the config of g
// governs, and in each folder below one that a line of level names: a config is
// held to a rule in no folder where the rule is at report, and everywhere else
// as before. folder is the project's, from the repository's root.
func (p pluginTools) atReport(folder string, g configGroup, rule string) bool {
	i := slices.IndexFunc(p.book.Rules, func(r model.Rule) bool { return string(r.ID) == rule })
	if i < 0 || len(g.folders) == 0 {
		return false
	}
	if folder == "." {
		folder = ""
	}
	var asked []string
	for _, dir := range g.folders {
		at := strings.TrimPrefix(strings.TrimPrefix(dir, folder), "/")
		if at == "." {
			at = ""
		}
		asked = append(asked, at)
		for _, k := range p.levels {
			for _, in := range k.In {
				if at == "" || strings.HasPrefix(in, at+"/") {
					asked = append(asked, in)
				}
			}
		}
	}
	return !slices.ContainsFunc(asked, func(at string) bool {
		k, ok := project.LevelAt(p.levels, p.book.Rules[i], p.day, at)
		return !ok || k.Is != model.LoudReport
	})
}
