package coreapi

// What the pin's lines of skip leave out of a project's build (spec S16): the
// build is handed them as left_out, and the plugin leaves the rules out.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// pinLeftOut is what the lines of skip of the project in folder leave out of
// its build on day, each rule of book by its id, the folders from the
// repository's root. A line whose day has passed, or one with an until and no
// day to judge it on, leaves out nothing.
func pinLeftOut(book model.Book, folder string, take []model.Take, skips []model.Skip, day string) []plugin.RuleLeftOut {
	held := make(map[model.RuleID]bool, len(book.Rules))
	for _, r := range book.Rules {
		held[r.ID] = true
	}
	out := []plugin.RuleLeftOut{}
	for _, s := range project.LineSkips(take, skips, book.Rules) {
		// a folder that a lift touches is told apart by folder in the packages
		// (partedBy), and so is a lifted line of the whole project
		in := slices.DeleteFunc(slices.Clone(s.In), func(f string) bool { return project.LiftedIn(s, f) })
		if len(s.Except) > 0 && len(in) == 0 {
			continue
		}
		first, whole := "", s
		if len(in) > 0 {
			first = in[0]
		}
		whole.Except = nil
		if !held[model.RuleID(s.Rule)] || project.SkipMisses(whole, model.RuleID(s.Rule), first, day) != "" {
			continue
		}
		folders := make([]string, len(in))
		for i, f := range in {
			folders[i] = path.Join(folder, f)
		}
		slices.Sort(folders)
		out = append(out, plugin.RuleLeftOut{Rule: s.Rule, Folders: folders, Until: s.Until})
	}
	if len(take) > 0 {
		for _, r := range book.Rules {
			if slices.ContainsFunc(take, func(k model.Take) bool { return project.LineNames(r, k.Rule, k.Subject) }) {
				continue
			}
			// Not taken anywhere, whatever a line of skip says of a folder.
			out = slices.DeleteFunc(out, func(l plugin.RuleLeftOut) bool { return l.Rule == string(r.ID) })
			out = append(out, plugin.RuleLeftOut{Rule: string(r.ID), Folders: []string{}})
		}
	}
	slices.SortStableFunc(out, func(a, b plugin.RuleLeftOut) int { return strings.Compare(a.Rule, b.Rule) })
	return out
}

// withKept is left with what the skips answered for in this run leave out:
// the pin the plan writes holds them, and a check of it builds without their
// rules.
func (o ownSettings) withKept(book model.Book, left []plugin.RuleLeftOut) []plugin.RuleLeftOut {
	if o.keep == nil || len(o.keep.added) == 0 {
		return left
	}
	out := slices.Concat(left, pinLeftOut(book, o.folder, nil, o.keep.added, o.keep.today))
	slices.SortStableFunc(out, func(a, b plugin.RuleLeftOut) int { return strings.Compare(a.Rule, b.Rule) })
	return out
}

// withoutLeftOut is packages as left leaves them, for a request that takes no
// left_out: a rule is in no entry of a package whose folder it is left out of,
// and an entry with no rule left is none.
func withoutLeftOut(packages []plugin.BuildPackage, left []plugin.RuleLeftOut) []plugin.BuildPackage {
	out := slices.Clone(packages)
	for i, pkg := range out {
		gone := func(rule string) bool { return leftOutOf(left, pkg.Folder, rule) }
		entries := []plugin.BuildEntry{}
		for _, e := range pkg.Entries {
			rules := slices.DeleteFunc(slices.Clone(e.Rules), gone)
			if len(rules) == 0 && len(e.Rules) > 0 {
				continue
			}
			e.Rules = rules
			entries = append(entries, e)
		}
		out[i].Entries = entries
	}
	return out
}

// leftOutOf says whether left leaves rule out of the whole of folder.
func leftOutOf(left []plugin.RuleLeftOut, folder, rule string) bool {
	return slices.ContainsFunc(left, func(l plugin.RuleLeftOut) bool {
		return l.Rule == rule && covers(l.Folders, folder)
	})
}
