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
	byTarget := slices.Contains(book.Identity.HandWrittenPresets, tool)
	entries, err := link.Narrowed(judgedIn(units, book.Rules), entries, byTarget)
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
		filed, _, _ := clashing(link.ByFiles(reachOf(scope, rules), entries), byTarget, rules)
		if pkg.Entries, err = buildEntries(tool, filed); err != nil {
			return nil, err
		}
		out = append(out, pkg)
	}
	return out, nil
}

// clashing parts filed, one folder's entries, into those it takes and those of
// a key it is told two ways: rules that apply apart state it so, and the folder
// follows two of them. Neither is written. A side only trial rules of the
// folder hold gives way to one an active rule holds: it is outvoted.
func clashing(filed []link.Filed, byTarget bool, rules map[model.RuleID]model.Rule) (kept, clashed, outvoted []link.Filed) {
	of := func(f link.Filed) [2]string {
		if byTarget {
			return [2]string{f.Binding.Key, string(f.Binding.Target)}
		}
		return [2]string{f.Binding.Key}
	}
	// by key, each side the folder is told, and whether an active rule holds it
	sides := map[[2]string]map[int]bool{}
	for _, f := range filed {
		if f.Side == 0 {
			continue
		}
		if sides[of(f)] == nil {
			sides[of(f)] = map[int]bool{}
		}
		sides[of(f)][f.Side] = sides[of(f)][f.Side] ||
			slices.ContainsFunc(f.Rules, func(id model.RuleID) bool { return rules[id].Status != model.Trial })
	}
	for _, f := range filed {
		active := 0
		for _, is := range sides[of(f)] {
			if is {
				active++
			}
		}
		switch {
		case f.Side == 0:
			kept = append(kept, f)
		case active > 0 && !sides[of(f)][f.Side]:
			outvoted = append(outvoted, f)
		case active > 1 || active == 0 && len(sides[of(f)]) > 1:
			clashed = append(clashed, f)
		default:
			kept = append(kept, f)
		}
	}
	return kept, clashed, outvoted
}

// A clash is a key that rules of one folder or more set two ways: held by
// neither, or, where trial says so, not as the trial rules of rules state it.
type clash struct {
	trial   bool
	key     string
	rules   []model.RuleID
	folders []string
}

// clashes are the keys clashing takes out of the packages of units, and those
// whose trial statement it leaves out, each with its rules and the folders that
// follow them, in the order first met.
func clashes(book model.Book, tool string, units []unit, entries []link.Entry) []clash {
	rules := make(map[model.RuleID]model.Rule, len(book.Rules))
	for _, r := range book.Rules {
		rules[r.ID] = r
	}
	byTarget := slices.Contains(book.Identity.HandWrittenPresets, tool)
	var out []clash
	for _, u := range units {
		_, clashed, outvoted := clashing(link.ByFiles(reachOf(u.scope, rules), entries), byTarget, rules)
		out = addClashes(out, u.dir, false, clashed)
		out = addClashes(out, u.dir, true, outvoted)
	}
	return out
}

// addClashes adds to out what filed, the items of the folder dir, says of each
// of their keys.
func addClashes(out []clash, dir string, trial bool, filed []link.Filed) []clash {
	met := map[string][]model.RuleID{}
	var keys []string
	for _, f := range filed {
		if _, ok := met[f.Binding.Key]; !ok {
			keys = append(keys, f.Binding.Key)
		}
		met[f.Binding.Key] = append(met[f.Binding.Key], f.Rules...)
	}
	for _, key := range keys {
		ids := met[key]
		slices.Sort(ids)
		ids = slices.Compact(ids)
		i := slices.IndexFunc(out, func(c clash) bool { return c.trial == trial && c.key == key && slices.Equal(c.rules, ids) })
		if i < 0 {
			i, out = len(out), append(out, clash{trial: trial, key: key, rules: ids})
		}
		out[i].folders = append(out[i].folders, dir)
	}
	return out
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
	// of a key that rules apart state two ways, a release holds only the
	// statement that alone an active rule holds
	entries = slices.DeleteFunc(slices.Clone(entries), func(e link.Entry) bool { return !e.Released() })
	filed := link.ByFiles(link.ReleaseReach(rules), entries)
	built, err := buildEntries(tool, filed)
	if err != nil {
		return plugin.BuildRequest{}, nil, err
	}
	// a release has no project to look at: a rule that names an ending is enough
	req.Packages = namedEndings(m, book.Rules, func(string) bool { return true }, []plugin.BuildPackage{{Tags: []string{}, Entries: built}})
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
