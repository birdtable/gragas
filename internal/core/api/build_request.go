package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// buildPackages is the packages of a build or compare request for tool: each of
// units with its tags and the entries it holds, each over the files the apply
// function gives its rules.
func buildPackages(book model.Book, tool string, units []unit, entries []link.Entry) ([]plugin.BuildPackage, error) {
	rules := make(map[model.RuleID]model.Rule, len(book.Rules))
	for _, r := range book.Rules {
		rules[r.ID] = r
	}
	out := []plugin.BuildPackage{}
	for _, u := range units {
		scope, at := u.scope, u.dir
		if at == "." {
			at = ""
		}
		tags := append(model.DeclaredTags(scope.Parts, scope.Kinds), scope.Tags...)
		slices.Sort(tags)
		pkg := plugin.BuildPackage{Folder: at, Tags: slices.Compact(tags), Entries: []plugin.BuildEntry{}}
		for _, f := range link.ByFiles(link.ReachOf(scope, rules), entries) {
			e, err := presetEntry(tool, f.Entry)
			if err != nil {
				return nil, err
			}
			pkg.Entries = append(pkg.Entries, plugin.BuildEntry{Key: e.Key, Target: e.Target, Severity: e.Severity, Off: e.Off, Value: e.Value, Options: e.Options, Trial: e.Trial, Rules: e.Rules, Files: f.Files, Exempt: f.Exempt})
		}
		out = append(out, pkg)
	}
	return out, nil
}
