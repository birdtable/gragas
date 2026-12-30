package coreapi

// The rules whose files are meant from the repository's root, in a project that
// lies in a folder of it.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// fromTheRoot names, in a project below its repository's root, the rules in
// scope that its folder keeps from their files: those with a glob meant from
// the root (project.FromTheRoot), whose files are not looked at from there, and
// those whose globs no built file can hold, where the folder's name is not
// plain. A must rule among them is not judged. folders is, by tool, the folder
// its paths are counted from.
func fromTheRoot(out model.ProjectCheck, l project.Loaded, rules []model.Rule, judged func(model.RuleID) bool, folders map[string]string) model.ProjectCheck {
	if !belowRoot(l.Folder) {
		return out
	}
	unjudged := func(r model.Rule) {
		if r.Strength == model.Must && !slices.Contains(out.Unread, r.ID) {
			out.Unread = append(out.Unread, r.ID)
		}
	}
	var all, some, lifts, unwritten []string
	for _, r := range rules {
		if !judged(r.ID) {
			continue
		}
		paths, exempt := ruleGlobs(r)
		if slices.ContainsFunc(exempt, project.FromTheRoot) {
			lifts = append(lifts, string(r.ID))
		}
		switch {
		case allFromTheRoot(r.Files) || allFromTheRoot(paths):
			all = append(all, string(r.ID))
			unjudged(r)
		case slices.ContainsFunc(slices.Concat(r.Files, paths), project.FromTheRoot):
			some = append(some, string(r.ID))
			unjudged(r)
		}
		if !project.PlainFolder(l.Folder) && needsAPrefix(r, slices.Concat(paths, exempt), folders) {
			unwritten = append(unwritten, string(r.ID))
			unjudged(r)
		}
	}
	const why = " meant from the repository's root, and this project lies in a folder of it: "
	say := func(counted bool, msg string, ids []string) {
		if len(ids) > 0 {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Counted: counted, Msg: msg + strings.Join(ids, ", ")})
		}
	}
	say(true, "files below .github are"+why+"not judged: ", all)
	say(true, "files below .github are"+why+"of these rules they are not judged: ", some)
	say(false, "exemptions for files below .github are"+why+"they lift nothing here: ", lifts)
	say(true, "no built file can hold the globs of a rule here, since the name of the project's folder holds a glob character, so these rules are not judged: ", unwritten)
	return out
}

// ruleGlobs is the globs of r's scope and those of its exemptions.
func ruleGlobs(r model.Rule) (paths, exempt []string) {
	if r.Scope != nil {
		paths = r.Scope.Paths
	}
	for _, e := range r.Exemptions {
		exempt = append(exempt, e.Paths...)
	}
	return paths, exempt
}

// needsAPrefix is whether the project's folder is written in front of one of
// globs, those of r, for a tool r is bound to.
func needsAPrefix(r model.Rule, globs []string, folders map[string]string) bool {
	return slices.ContainsFunc(configBindings(r), func(b audit.Binding) bool { return folders[b.Tool] == countsRepository }) &&
		slices.ContainsFunc(globs, func(g string) bool { return !project.FromTheRoot(g) })
}

// allFromTheRoot is whether globs holds some and every one is meant from the
// repository's root.
func allFromTheRoot(globs []string) bool {
	return len(globs) > 0 && !slices.ContainsFunc(globs, func(g string) bool { return !project.FromTheRoot(g) })
}
