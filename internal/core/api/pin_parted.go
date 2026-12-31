package coreapi

// What a package's lines of take and skip part between the folders of a build
// (spec S16). A build's left_out leaves a rule out of a folder and what lies
// below it, and can't put one back below, so a rule that holds in a package and
// not beside it is taken out of the other packages' entries instead.

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// parts are the rules that a package's line has in force in its folder and not
// everywhere else, and those folders, from the repository's root.
type parts struct {
	rules   []model.Rule
	folders []string
	scope   project.Scope
}

// partedBy are what the lines of take and skip of the project in folder part on
// day: a rule whose skip a package lifts, and one that a package alone takes.
func partedBy(book model.Book, folder string, take []model.Take, skips []model.Skip, day string) parts {
	lines := project.LineSkips(take, skips, book.Rules)
	out := parts{scope: project.ScopeFrom(nil).Under(folder, take, lines, day)}
	root := slices.ContainsFunc(take, func(k model.Take) bool { return k.Package == "" })
	for _, r := range book.Rules {
		var in []string
		for _, s := range lines {
			if s.Rule == string(r.ID) {
				in = append(in, liftFolders(s)...)
			}
		}
		if root {
			in = append(in, takenByPackagesAlone(r, take)...)
		}
		if len(in) == 0 {
			continue
		}
		out.rules = append(out.rules, r)
		for _, f := range in {
			out.folders = append(out.folders, path.Join(folder, f))
		}
	}
	slices.Sort(out.folders)
	out.folders = slices.Compact(out.folders)
	return out
}

// takenByPackagesAlone are the folders in which a package's take names r,
// none where a line of the project's own names it too.
func takenByPackagesAlone(r model.Rule, take []model.Take) []string {
	var in []string
	for _, k := range take {
		switch {
		case !project.LineNames(r, k.Rule, k.Subject):
		case k.Package == "":
			return nil
		default:
			in = append(in, k.In...)
		}
	}
	return in
}

// apply is packages with a package for each parted folder, made from the
// nearest one above it, and each parted rule in the entries of those packages
// alone where it is in force.
func (p parts) apply(packages []plugin.BuildPackage) []plugin.BuildPackage {
	if len(p.rules) == 0 {
		return packages
	}
	out := slices.Clone(packages)
	for _, folder := range p.folders {
		best := -1
		for i, pkg := range out {
			if (pkg.Folder == "" || folder == pkg.Folder || strings.HasPrefix(folder, pkg.Folder+"/")) && (best < 0 || len(pkg.Folder) > len(out[best].Folder)) {
				best = i
			}
		}
		if best >= 0 && out[best].Folder != folder {
			below := out[best]
			below.Folder = folder
			out = append(out, below)
		}
	}
	slices.SortStableFunc(out, func(a, b plugin.BuildPackage) int { return strings.Compare(a.Folder, b.Folder) })
	for i, pkg := range out {
		var left []plugin.RuleLeftOut
		for _, r := range p.rules {
			if v, _, _ := p.scope.InForce(r, pkg.Folder); v != project.InScope {
				left = append(left, plugin.RuleLeftOut{Rule: string(r.ID), Folders: []string{}})
			}
		}
		out[i] = withoutLeftOut(out[i:i+1], left)[0]
	}
	return out
}

// noteOneConfig says of a tool with one config for the whole repository that
// the parted rules in its packages can't be told apart by folder.
func noteOneConfig(m plugin.Tool, p parts, packages []plugin.BuildPackage, to *toPlace) {
	if m.Build == nil || m.Build.Readback == nil || m.Build.Readback.Scope == nil || len(p.rules) == 0 {
		return
	}
	asked := rulesAsked(packages)
	var ids []string
	for _, r := range p.rules {
		if asked[r.ID] {
			ids = append(ids, string(r.ID))
		}
	}
	if len(ids) == 0 {
		return
	}
	said := func(say func(string) string) string {
		return fmt.Sprintf("%s has one config for the whole repository, so %s can't hold in some folders alone: what one package asks of it holds in every folder",
			say(m.Tool), say(strings.Join(ids, ", ")))
	}
	to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	to.oneConfig = said
}

// liftFolders are the folders a lifted line s is told apart by: those of its
// lifts, and each of its own with a lift below it, which holds the line's skip
// outside the lift.
func liftFolders(s model.Skip) []string {
	out := slices.Clone(s.Except)
	for _, f := range s.In {
		if project.LiftedIn(s, f) {
			out = append(out, f)
		}
	}
	return out
}
