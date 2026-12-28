package coreapi

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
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
	entries, err := link.Narrowed(judgedIn(units, book.Rules), entries, slices.Contains(book.Identity.HandWrittenPresets, tool))
	if err != nil {
		return nil, fmt.Errorf("narrow the options of %s: %w", tool, err)
	}
	out := []plugin.BuildPackage{}
	for _, u := range units {
		scope, at := u.scope, u.dir
		if at == "." {
			at = ""
		}
		tags := append(model.DeclaredTags(scope.Parts, scope.Kinds), scope.Tags...)
		slices.Sort(tags)
		pkg := plugin.BuildPackage{Folder: at, Tags: slices.Compact(tags)}
		if pkg.Entries, err = buildEntries(tool, link.ByFiles(reachOf(scope, rules), entries)); err != nil {
			return nil, err
		}
		out = append(out, pkg)
	}
	return out, nil
}

// judgedIn is whether a rule of rules is judged in any of units, as reachOf
// judges it in one. The build and check both narrow by it.
func judgedIn(units []unit, rules []model.Rule) func(model.RuleID) bool {
	judged := map[model.RuleID]bool{}
	for _, r := range rules {
		judged[r.ID] = slices.ContainsFunc(units, func(u unit) bool { return u.scope.Applies(r).Verdict == project.InScope })
	}
	return func(id model.RuleID) bool { return judged[id] }
}

// reachOf is the Reach of a package of scope, as the apply function answers
// each rule of rules there. A rule that is undecided is not judged.
func reachOf(scope project.Scope, rules map[model.RuleID]model.Rule) link.Reach {
	return func(id model.RuleID) (bool, []string, []string) {
		a := scope.Applies(rules[id])
		var lifted []string
		for _, e := range a.Except {
			lifted = append(lifted, e.Paths...)
		}
		return a.Verdict == project.InScope, a.Files, lifted
	}
}

// buildEntries is filed as build takes them.
func buildEntries(tool string, filed []link.Filed) ([]plugin.BuildEntry, error) {
	out := []plugin.BuildEntry{}
	for _, f := range filed {
		e, err := presetEntry(tool, f.Entry)
		if err != nil {
			return nil, err
		}
		out = append(out, plugin.BuildEntry{Key: e.Key, Target: e.Target, Severity: e.Severity, Off: e.Off, Value: e.Value, Options: e.Options, Trial: e.Trial, Rules: e.Rules, Files: f.Files, Exempt: f.Exempt})
	}
	return out, nil
}

// releaseBuild is what a release asks a plugin's build for tool: one package at
// the root with every entry that has a rule, in the files the rule itself
// names, with no line of a project's and nothing a project decided. asked is the
// package's entries, in the request's order.
func releaseBuild(book model.Book, tool string, m plugin.Tool, inputs []plugin.File, entries []link.Entry) (plugin.BuildRequest, []link.Entry, error) {
	req, err := buildRequest(tool, m, inputs, entries)
	if err != nil {
		return plugin.BuildRequest{}, nil, err
	}
	rules := make(map[model.RuleID]model.Rule, len(book.Rules))
	for _, r := range book.Rules {
		rules[r.ID] = r
	}
	filed := link.ByFiles(link.ReleaseReach(rules), entries)
	built, err := buildEntries(tool, filed)
	if err != nil {
		return plugin.BuildRequest{}, nil, err
	}
	req.Packages = []plugin.BuildPackage{{Tags: []string{}, Entries: built}}
	asked := make([]link.Entry, len(filed))
	for i, f := range filed {
		asked[i] = f.Entry
	}
	return req, asked, nil
}

// buildRequest is what every build of tool is handed, a release's and a
// project's, at the lowest version the plugin serves: all but the packages and
// the project's own files. inputs are the files of the rulebook's presets the
// manifest names. An entry the plugin can't be given ends it.
func buildRequest(tool string, m plugin.Tool, inputs []plugin.File, entries []link.Entry) (plugin.BuildRequest, error) {
	var none plugin.BuildRequest
	if m.Build == nil {
		return none, fmt.Errorf("%s: the manifest names no build", tool)
	}
	vr, err := model.ParseRange(m.ToolVersions)
	if err != nil || vr.Lower.Version == "" {
		return none, fmt.Errorf("%s: the manifest's tool_versions %q names no lowest version to build for", tool, m.ToolVersions)
	}
	for _, e := range entries {
		if err := unfilled(tool, e); err != nil {
			return none, err
		}
		if e.Binding.Severity == model.SeverityOff && !slices.Contains(m.Needs, plugin.FeatureOffEntries) {
			return none, fmt.Errorf("%s: %s is bound off, and the plugin %s@%s does not need %s, so it would write the entry on: use a release of it whose manifest needs %s", tool, e.Binding.Key, m.Name, m.Version, plugin.FeatureOffEntries, plugin.FeatureOffEntries)
		}
	}
	req := plugin.BuildRequest{ToolVersion: vr.Lower.Version, VersionFrom: plugin.VersionFromManifest, Inputs: inputs,
		Places: canon.Object{}, Packages: []plugin.BuildPackage{}, Own: []plugin.File{},
		LeftOut: []plugin.RuleLeftOut{}, Level: []plugin.RuleLevel{}, Changed: []plugin.RuleChange{}, Shown: []plugin.RuleChange{}}
	if m.Build.Mark {
		mark := link.Mark()
		req.Mark = &mark
	}
	return req, nil
}
